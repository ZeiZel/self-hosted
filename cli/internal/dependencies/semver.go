package dependencies

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type version struct {
	major, minor, patch int64
	pre                 []string
}

var semanticVersion = regexp.MustCompile(`^v?(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*))?(\.(0|[1-9][0-9]*))?(-([0-9A-Za-z.-]+))?(\+[0-9A-Za-z.-]+)?$`)

func parseVersion(s string) (version, error) {
	var v version
	m := semanticVersion.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return v, fmt.Errorf("invalid semantic version")
	}
	parts := []*int64{&v.major, &v.minor, &v.patch}
	indexes := []int{1, 3, 5}
	for i := range parts {
		raw := m[indexes[i]]
		if raw != "" {
			n, e := strconv.ParseInt(raw, 10, 64)
			if e != nil {
				return v, fmt.Errorf("invalid semantic version")
			}
			if n > 1000000000 {
				return v, fmt.Errorf("semantic version component is too large")
			}
			*parts[i] = n
		}
	}
	if m[7] != "" {
		v.pre = strings.Split(m[7], ".")
		for _, part := range v.pre {
			if part == "" {
				return version{}, fmt.Errorf("invalid prerelease")
			}
		}
	}
	return v, nil
}
func compare(a, b version) int {
	for _, pair := range [][2]int64{{a.major, b.major}, {a.minor, b.minor}, {a.patch, b.patch}} {
		if pair[0] < pair[1] {
			return -1
		}
		if pair[0] > pair[1] {
			return 1
		}
	}
	if len(a.pre) == 0 && len(b.pre) > 0 {
		return 1
	}
	if len(a.pre) > 0 && len(b.pre) == 0 {
		return -1
	}
	for i := 0; i < len(a.pre) && i < len(b.pre); i++ {
		x, y := a.pre[i], b.pre[i]
		nx, ex := strconv.ParseUint(x, 10, 64)
		ny, ey := strconv.ParseUint(y, 10, 64)
		switch {
		case ex == nil && ey == nil:
			if nx < ny {
				return -1
			}
			if nx > ny {
				return 1
			}
		case ex == nil:
			return -1
		case ey == nil:
			return 1
		default:
			if x < y {
				return -1
			}
			if x > y {
				return 1
			}
		}
	}
	if len(a.pre) < len(b.pre) {
		return -1
	}
	if len(a.pre) > len(b.pre) {
		return 1
	}
	return 0
}
func Satisfies(actual, constraint string) (bool, error) {
	v, e := parseVersion(actual)
	if e != nil {
		return false, e
	}
	if len(v.pre) > 0 && !strings.Contains(constraint, "-") {
		return false, nil
	}
	if strings.TrimSpace(constraint) == "" || strings.TrimSpace(constraint) == "*" {
		return true, nil
	}
	for _, alternative := range strings.Split(constraint, "||") {
		tokens := strings.Fields(strings.ReplaceAll(alternative, ",", " "))
		if len(tokens) == 0 {
			return false, fmt.Errorf("invalid version constraint")
		}
		ok := true
		for i := 0; i < len(tokens); i++ {
			token := tokens[i]
			if (token == ">" || token == ">=" || token == "<" || token == "<=" || token == "=" || token == "~" || token == "^") && i+1 < len(tokens) {
				i++
				token += tokens[i]
			}
			op := "="
			for _, p := range []string{">=", "<=", ">", "<", "=", "~", "^"} {
				if strings.HasPrefix(token, p) {
					op = p
					token = strings.TrimPrefix(token, p)
					break
				}
			}
			wild := strings.Split(token, ".")
			if strings.ContainsAny(token, "xX*") {
				if op != "=" {
					return false, fmt.Errorf("wildcard cannot use a comparator")
				}
				numbers := []int64{v.major, v.minor, v.patch}
				for j, part := range wild {
					if j >= 3 {
						return false, fmt.Errorf("invalid version wildcard")
					}
					if part == "x" || part == "X" || part == "*" {
						break
					}
					n, e := strconv.ParseInt(part, 10, 64)
					if e != nil {
						return false, fmt.Errorf("invalid version wildcard")
					}
					if numbers[j] != n {
						ok = false
					}
				}
				continue
			}
			target, e := parseVersion(token)
			if e != nil {
				return false, e
			}
			cmp := compare(v, target)
			switch op {
			case "=":
				ok = ok && cmp == 0
			case ">=":
				ok = ok && cmp >= 0
			case "<=":
				ok = ok && cmp <= 0
			case ">":
				ok = ok && cmp > 0
			case "<":
				ok = ok && cmp < 0
			case "~":
				upper := version{major: target.major, minor: target.minor + 1}
				if !strings.Contains(token, ".") {
					upper = version{major: target.major + 1}
				}
				ok = ok && cmp >= 0 && compare(v, upper) < 0
			case "^":
				upper := version{major: target.major + 1}
				if target.major == 0 {
					upper = version{minor: target.minor + 1}
					if target.minor == 0 {
						upper = version{patch: target.patch + 1}
					}
				}
				ok = ok && cmp >= 0 && compare(v, upper) < 0
			}
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}
