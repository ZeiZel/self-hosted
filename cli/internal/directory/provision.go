package directory

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/go-ldap/ldap/v3"
	"regexp"
	"strings"
)

type Record struct {
	ID, DN, DisplayName, Mail, Department, Kind string
	Groups                                      []string
}

// Collect uses one paged search. Never publish a partial page or a ranged attribute.
func (a *AD) Collect(ctx context.Context, actor Actor, base, filter string) ([]Record, error) {
	if !a.inOU(base) {
		return nil, errors.New("outside configured base")
	}
	if err := a.authorize(ctx, actor, "directory:sync", base); err != nil {
		return nil, err
	}
	if filter == "" {
		filter = "(objectClass=*)"
	}
	if _, err := ldap.CompileFilter(filter); err != nil {
		return nil, err
	}
	conn, err := a.connect(false)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	filter = "(&(|(objectClass=group)(&(objectCategory=person)(objectClass=user)(!(objectClass=computer))(!(userAccountControl:1.2.840.113556.1.4.803:=2))))" + filter + ")"
	req := ldap.NewSearchRequest(base, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 45, false, filter, []string{"objectGUID", "displayName", "mail", "department", "objectClass", "memberOf", "cn"}, nil)
	result, err := conn.SearchWithPaging(req, 400)
	if err != nil || len(result.Referrals) != 0 || len(result.Entries) == 0 || len(result.Entries) > 100000 {
		return nil, errors.New("incomplete directory search")
	}
	records := make([]Record, 0, len(result.Entries))
	for _, entry := range result.Entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := entry.GetRawAttributeValue("objectGUID")
		if len(id) != 16 || !a.inOU(entry.DN) {
			return nil, errors.New("invalid object identity")
		}
		for _, attr := range entry.Attributes {
			if strings.HasPrefix(strings.ToLower(attr.Name), "memberof;") {
				return nil, errors.New("truncated directory membership")
			}
		}
		item := Record{ID: base64.RawURLEncoding.EncodeToString(id), DN: entry.DN, DisplayName: entry.GetAttributeValue("displayName"), Mail: entry.GetAttributeValue("mail"), Department: entry.GetAttributeValue("department"), Groups: entry.GetAttributeValues("memberOf"), Kind: "user"}
		if item.DisplayName == "" {
			item.DisplayName = entry.GetAttributeValue("cn")
		}
		for _, v := range entry.GetAttributeValues("objectClass") {
			if strings.EqualFold(v, "group") {
				item.Kind = "group"
			}
		}
		records = append(records, item)
	}
	return records, nil
}

// New accounts stay disabled. Activation and credential enrollment belong to AD.
// Editing is deliberately limited to display name and department.
func (a *AD) Profile(ctx context.Context, actor Actor, dn, account, name, department string, create bool) (err error) {
	action := "directory:profile:write"
	if create {
		action = "directory:create"
		if !regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,19}$").MatchString(account) {
			return errors.New("invalid account")
		}
		dn = "CN=" + ldap.EscapeDN(account) + "," + dn
	}
	if !a.config.WritesEnabled || !a.inOU(dn) || strings.TrimSpace(name) == "" || len(name) > 128 || len(department) > 64 {
		return errors.New("invalid or unauthorized profile")
	}
	if err = a.authorize(ctx, actor, action, dn); err != nil {
		return err
	}
	defer func() {
		outcome := "success"
		if err != nil {
			outcome = "error"
		}
		if a.audit(ctx, actor, action, dn, outcome, "profile operation") != nil {
			err = errors.New("profile audit unavailable")
		}
	}()
	a.mu.Lock()
	defer a.mu.Unlock()
	conn, err := a.connect(true)
	if err != nil {
		return err
	}
	defer conn.Close()
	attrs := []string{"objectSid", "objectGUID", "adminCount", "displayName", "department", "memberOf"}
	filter := "(&(objectCategory=person)(objectClass=user)(!(objectClass=computer)))"
	if create {
		add := ldap.NewAddRequest(dn, nil)
		add.Attribute("objectClass", []string{"top", "person", "organizationalPerson", "user"})
		add.Attribute("cn", []string{account})
		add.Attribute("sAMAccountName", []string{account})
		add.Attribute("userAccountControl", []string{"514"})
		add.Attribute("displayName", []string{name})
		if department != "" {
			add.Attribute("department", []string{department})
		}
		if err = conn.Add(add); err != nil {
			return errors.New("account creation denied or unavailable")
		}
	} else {
		obj, e := findBase(conn, dn, filter, attrs)
		if e != nil || protectedSID(obj.GetRawAttributeValue("objectSid")) || obj.GetAttributeValue("adminCount") == "1" {
			return errors.New("protected or invalid account")
		}
		for _, attr := range obj.Attributes {
			if strings.HasPrefix(strings.ToLower(attr.Name), "memberof;") {
				return errors.New("truncated directory membership")
			}
		}
		for _, group := range obj.GetAttributeValues("memberOf") {
			if err = a.verifyGroupChain(conn, group); err != nil {
				return err
			}
		}
		edit := ldap.NewModifyRequest(dn, nil)
		edit.Replace("displayName", []string{name})
		if department != "" {
			edit.Replace("department", []string{department})
		} else if obj.GetAttributeValue("department") != "" {
			edit.Delete("department", nil)
		}
		if err = conn.Modify(edit); err != nil {
			return errors.New("profile update rejected")
		}
	}
	check, e := findBase(conn, dn, filter, attrs)
	if e != nil || check.GetAttributeValue("displayName") != name || check.GetAttributeValue("department") != department {
		return errors.New("profile readback failed")
	}
	return nil
}
