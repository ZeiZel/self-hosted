// Package directory provides read-only directory synchronization and scoped AD writes.
package directory

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/go-ldap/ldap/v3"
)

type Actor struct {
	Issuer  string
	Subject string
}
type Decision struct {
	Actor    Actor
	Action   string
	Target   string
	Decision string
	Reason   string
	At       time.Time
}
type Authorizer interface {
	Authorize(context.Context, Actor, string, string) error
}
type Auditor interface {
	Record(context.Context, Decision) error
}
type ADConfig struct {
	URL               string   `json:"url"`
	StartTLS          bool     `json:"startTLS"`
	ReadBindDN        string   `json:"readBindDN"`
	ReadPasswordFile  string   `json:"readPasswordFile"`
	WriteBindDN       string   `json:"writeBindDN"`
	WritePasswordFile string   `json:"writePasswordFile"`
	WritesEnabled     bool     `json:"writesEnabled"`
	AllowedOUs        []string `json:"allowedOUs"`
	AllowedGroups     []string `json:"allowedGroups"`
	ProtectedGroups   []string `json:"protectedGroups"`
}
type AD struct {
	config     ADConfig
	authorizer Authorizer
	auditor    Auditor
	mu         sync.Mutex
}
type DirectoryPerson struct{ SourceID, DN, AccountName, DisplayName, Email string }

func NewAD(c ADConfig, authorizer Authorizer, auditor Auditor) (*AD, error) {
	u, e := url.Parse(c.URL)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "ldaps" && !(u.Scheme == "ldap" && c.StartTLS)) || c.ReadBindDN == "" || c.ReadPasswordFile == "" || len(c.AllowedOUs) == 0 || authorizer == nil || auditor == nil {
		return nil, errors.New("invalid AD configuration")
	}
	if c.WritesEnabled && (c.WriteBindDN == "" || c.WritePasswordFile == "" || len(c.AllowedGroups) == 0 || len(c.ProtectedGroups) == 0 || strings.EqualFold(c.WriteBindDN, c.ReadBindDN)) {
		return nil, errors.New("delegated writes require separate credentials and explicit group boundaries")
	}
	for _, dns := range [][]string{c.AllowedOUs, c.AllowedGroups, c.ProtectedGroups} {
		for _, dn := range dns {
			if _, e := ldap.ParseDN(dn); e != nil {
				return nil, errors.New("invalid configured DN")
			}
		}
	}
	return &AD{config: c, authorizer: authorizer, auditor: auditor}, nil
}
func privateFile(path string) (string, error) {
	st, e := os.Stat(path)
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return "", errors.New("directory credentials unavailable")
	}
	b, e := os.ReadFile(path)
	if e != nil || len(b) == 0 || len(b) > 8192 {
		return "", errors.New("directory credentials unavailable")
	}
	value := strings.TrimSpace(string(b))
	if value == "" {
		return "", errors.New("directory credentials unavailable")
	}
	return value, nil
}
func (a *AD) connect(write bool) (*ldap.Conn, error) {
	u, _ := url.Parse(a.config.URL)
	passwordFile, bindDN := a.config.ReadPasswordFile, a.config.ReadBindDN
	if write {
		if !a.config.WritesEnabled {
			return nil, errors.New("directory is read-only")
		}
		passwordFile, bindDN = a.config.WritePasswordFile, a.config.WriteBindDN
	}
	password, e := privateFile(passwordFile)
	if e != nil {
		return nil, e
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()}
	conn, e := ldap.DialURL(a.config.URL, ldap.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}), ldap.DialWithTLSConfig(tlsConfig))
	if e != nil {
		return nil, errors.New("directory unavailable")
	}
	conn.SetTimeout(15 * time.Second)
	if u.Scheme == "ldap" {
		if e = conn.StartTLS(tlsConfig); e != nil {
			conn.Close()
			return nil, errors.New("directory TLS unavailable")
		}
	}
	if e = conn.Bind(bindDN, password); e != nil {
		conn.Close()
		return nil, errors.New("directory bind unavailable")
	}
	return conn, nil
}
func (a *AD) inOU(raw string) bool {
	dn, e := ldap.ParseDN(raw)
	if e != nil {
		return false
	}
	for _, value := range a.config.AllowedOUs {
		base, _ := ldap.ParseDN(value)
		if base.EqualFold(dn) || base.AncestorOfFold(dn) {
			return true
		}
	}
	return false
}
func sameDN(a, b string) bool {
	x, e := ldap.ParseDN(a)
	if e != nil {
		return false
	}
	y, e := ldap.ParseDN(b)
	return e == nil && x.EqualFold(y)
}
func (a *AD) allowedGroup(raw string) bool {
	if !a.inOU(raw) {
		return false
	}
	for _, dn := range a.config.AllowedGroups {
		if sameDN(dn, raw) {
			return true
		}
	}
	return false
}
func (a *AD) audit(ctx context.Context, actor Actor, action, target, decision, reason string) error {
	return a.auditor.Record(ctx, Decision{Actor: actor, Action: action, Target: target, Decision: decision, Reason: reason, At: time.Now().UTC()})
}
func (a *AD) authorize(ctx context.Context, actor Actor, action, target string) error {
	if actor.Issuer == "" || actor.Subject == "" {
		return errors.New("authenticated actor required")
	}
	if e := a.authorizer.Authorize(ctx, actor, action, target); e != nil {
		if err := a.audit(ctx, actor, action, target, "deny", "authorization failed"); err != nil {
			return errors.New("audit unavailable")
		}
		return errors.New("authorization denied or unavailable")
	}
	if e := a.audit(ctx, actor, action, target, "allow", "authorized"); e != nil {
		return errors.New("audit unavailable")
	}
	return nil
}

// SearchPeople returns stable objectGUID identifiers. It never writes directory state.
func (a *AD) SearchPeople(ctx context.Context, actor Actor, base, query string) (people []DirectoryPerson, err error) {
	defer func() {
		decision, reason := "success", "directory read completed"
		if err != nil {
			decision, reason = "error", "directory read failed or denied"
		}
		if auditErr := a.audit(ctx, actor, "directory:read", base, decision, reason); auditErr != nil {
			people = nil
			err = errors.New("audit unavailable")
		}
	}()
	if !a.inOU(base) {
		return nil, errors.New("search base outside delegated OU")
	}
	if len(query) < 2 || len(query) > 128 {
		return nil, errors.New("search query length invalid")
	}
	if e := a.authorize(ctx, actor, "directory:read", base); e != nil {
		return nil, e
	}
	conn, e := a.connect(false)
	if e != nil {
		return nil, e
	}
	defer conn.Close()
	filter := fmt.Sprintf("(&(objectCategory=person)(objectClass=user)(|(sAMAccountName=*%s*)(displayName=*%s*)))", ldap.EscapeFilter(query), ldap.EscapeFilter(query))
	request := ldap.NewSearchRequest(base, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 500, 15, false, filter, []string{"objectGUID", "sAMAccountName", "displayName", "mail"}, nil)
	result, e := conn.SearchWithPaging(request, 200)
	if e != nil {
		return nil, errors.New("directory search unavailable")
	}
	people = make([]DirectoryPerson, 0, len(result.Entries))
	for _, entry := range result.Entries {
		guid := entry.GetRawAttributeValue("objectGUID")
		if len(guid) != 16 {
			return nil, errors.New("directory record missing stable identifier")
		}
		people = append(people, DirectoryPerson{SourceID: base64.RawURLEncoding.EncodeToString(guid), DN: entry.DN, AccountName: entry.GetAttributeValue("sAMAccountName"), DisplayName: entry.GetAttributeValue("displayName"), Email: entry.GetAttributeValue("mail")})
	}
	return people, nil
}
func findBase(conn *ldap.Conn, dn, filter string, attrs []string) (*ldap.Entry, error) {
	request := ldap.NewSearchRequest(dn, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 15, false, filter, attrs, nil)
	result, e := conn.Search(request)
	if e != nil || len(result.Entries) != 1 {
		return nil, errors.New("directory object unavailable")
	}
	return result.Entries[0], nil
}
func protectedSID(raw []byte) bool {
	if len(raw) < 12 {
		return true
	}
	count := int(raw[1])
	if len(raw) != 8+4*count || count == 0 {
		return true
	}
	rid := binary.LittleEndian.Uint32(raw[len(raw)-4:])
	switch rid {
	case 498, 500, 502, 512, 518, 519, 520, 544, 548, 549, 550, 551, 552, 572:
		return true
	}
	return false
}
func (a *AD) verifyGroupChain(conn *ldap.Conn, root string) error {
	queue := []string{root}
	visited := map[string]bool{}
	for len(queue) > 0 {
		dn := queue[0]
		queue = queue[1:]
		parsed, e := ldap.ParseDN(dn)
		if e != nil {
			return errors.New("invalid group ancestry")
		}
		key := strings.ToLower(parsed.String())
		if visited[key] {
			continue
		}
		visited[key] = true
		if len(visited) > 1000 {
			return errors.New("group ancestry limit exceeded")
		}
		for _, protected := range a.config.ProtectedGroups {
			if sameDN(protected, dn) {
				return errors.New("protected group ancestry")
			}
		}
		entry, e := findBase(conn, dn, "(objectClass=group)", []string{"objectSid", "adminCount", "memberOf"})
		if e != nil {
			return e
		}
		if entry.GetAttributeValue("adminCount") == "1" || protectedSID(entry.GetRawAttributeValue("objectSid")) {
			return errors.New("protected group ancestry")
		}
		for _, attribute := range entry.Attributes {
			if strings.HasPrefix(strings.ToLower(attribute.Name), "memberof;range=") {
				return errors.New("incomplete group ancestry")
			}
		}
		queue = append(queue, entry.GetAttributeValues("memberOf")...)
	}
	return nil
}

// SetMembership adds or removes only direct human-user membership in an allowed
// group. The caller must enforce AD-side delegated ACLs as an independent boundary.
func (a *AD) SetMembership(ctx context.Context, actor Actor, groupDN, userDN string, present bool) (err error) {
	defer func() {
		decision, reason := "success", "provider confirmed"
		if err != nil {
			decision, reason = "error", "membership change failed or denied"
		}
		if auditErr := a.audit(ctx, actor, "directory:membership:write", groupDN, decision, reason); auditErr != nil {
			err = errors.New("membership status or audit unavailable")
		}
	}()
	if !a.config.WritesEnabled {
		return errors.New("directory is read-only")
	}
	if !a.allowedGroup(groupDN) || !a.inOU(userDN) {
		return errors.New("object outside delegated boundary")
	}
	if e := a.authorize(ctx, actor, "directory:membership:write", groupDN); e != nil {
		return e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	conn, e := a.connect(true)
	if e != nil {
		return e
	}
	defer conn.Close()
	user, e := findBase(conn, userDN, "(&(objectCategory=person)(objectClass=user)(!(objectClass=computer)))", []string{"objectGUID", "objectSid", "adminCount"})
	if e != nil {
		return e
	}
	if len(user.GetRawAttributeValue("objectGUID")) != 16 || protectedSID(user.GetRawAttributeValue("objectSid")) || user.GetAttributeValue("adminCount") == "1" {
		return errors.New("protected or invalid user")
	}
	if e = a.verifyGroupChain(conn, groupDN); e != nil {
		return e
	}
	filter := "(&(objectClass=group)(member=" + ldap.EscapeFilter(userDN) + "))"
	request := ldap.NewSearchRequest(groupDN, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 15, false, filter, []string{"distinguishedName"}, nil)
	existing, e := conn.Search(request)
	if e != nil {
		return errors.New("membership read unavailable")
	}
	has := len(existing.Entries) == 1
	if has != present {
		change := ldap.NewModifyRequest(groupDN, nil)
		if present {
			change.Add("member", []string{userDN})
		} else {
			change.Delete("member", []string{userDN})
		}
		if e = conn.Modify(change); e != nil {
			return errors.New("directory write failed")
		}
	}
	after, e := conn.Search(request)
	if e != nil || ((len(after.Entries) == 1) != present) {
		return errors.New("membership readback failed")
	}
	return nil
}
