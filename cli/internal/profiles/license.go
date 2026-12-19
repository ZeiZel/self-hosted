package profiles

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type LicenseClass string

const (
	LicenseOpen       LicenseClass = "open"
	LicenseRestricted LicenseClass = "restricted"
	LicenseUnknown    LicenseClass = "unknown"
)

var spdxToken = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+-]*$`)
var openLicenses = map[string]bool{"MIT": true, "MIT-0": true, "Apache-2.0": true, "BSD-2-Clause": true, "BSD-3-Clause": true, "BSD-4-Clause": true, "ISC": true, "MPL-2.0": true, "GPL-2.0-only": true, "GPL-2.0-or-later": true, "GPL-3.0-only": true, "GPL-3.0-or-later": true, "AGPL-3.0-only": true, "AGPL-3.0-or-later": true, "LGPL-2.1-only": true, "LGPL-2.1-or-later": true, "LGPL-3.0-only": true, "LGPL-3.0-or-later": true, "EPL-2.0": true, "CDDL-1.0": true, "Artistic-2.0": true, "Unlicense": true, "0BSD": true, "BSL-1.0": true, "Zlib": true, "PostgreSQL": true, "CC0-1.0": true, "Apache-1.1": true, "OFL-1.1": true, "Python-2.0": true}
var exceptions = map[string]bool{"Classpath-exception-2.0": true, "LLVM-exception": true, "GCC-exception-3.1": true, "Autoconf-exception-3.0": true}

func atomLicense(token string) LicenseClass {
	if openLicenses[token] {
		return LicenseOpen
	}
	switch strings.ToLower(token) {
	case "licenseref-flipt-fcl", "licenseref-sparkyfitness", "noncommercial", "proprietary", "unlicensed", "sspl-1.0", "elastic-2.0", "busl-1.1", "license-ref-proprietary":
		return LicenseRestricted
	}
	if strings.HasPrefix(token, "LicenseRef-") {
		return LicenseUnknown
	}
	return LicenseUnknown
}
func conjunction(a, b LicenseClass) LicenseClass {
	if a == LicenseRestricted || b == LicenseRestricted {
		return LicenseRestricted
	}
	if a == LicenseUnknown || b == LicenseUnknown {
		return LicenseUnknown
	}
	return LicenseOpen
}
func alternative(a, b LicenseClass) LicenseClass {
	if a == LicenseOpen || b == LicenseOpen {
		return LicenseOpen
	}
	if a == LicenseUnknown || b == LicenseUnknown {
		return LicenseUnknown
	}
	return LicenseRestricted
}

// ClassifySPDX evaluates common SPDX identifiers and boolean expressions. Any
// unrecognized license or exception stays unknown and requires owner review.
func ClassifySPDX(expression string) (LicenseClass, error) {
	text := strings.TrimSpace(expression)
	if text == "" {
		return LicenseUnknown, nil
	}
	text = strings.NewReplacer("(", " ( ", ")", " ) ").Replace(text)
	tokens := strings.Fields(text)
	if len(tokens) > 128 {
		return LicenseUnknown, fmt.Errorf("license expression too long")
	}
	pos := 0
	var parseOr func(int) (LicenseClass, error)
	var parseAnd func(int) (LicenseClass, error)
	var parseAtom func(int) (LicenseClass, error)
	parseAtom = func(depth int) (LicenseClass, error) {
		if depth > 32 || pos >= len(tokens) {
			return LicenseUnknown, fmt.Errorf("invalid license expression")
		}
		t := tokens[pos]
		pos++
		if t == "(" {
			x, e := parseOr(depth + 1)
			if e != nil {
				return x, e
			}
			if pos >= len(tokens) || tokens[pos] != ")" {
				return LicenseUnknown, fmt.Errorf("invalid license expression")
			}
			pos++
			return x, nil
		}
		if !spdxToken.MatchString(t) || t == "AND" || t == "OR" || t == "WITH" {
			return LicenseUnknown, fmt.Errorf("invalid license expression")
		}
		x := atomLicense(t)
		if pos < len(tokens) && tokens[pos] == "WITH" {
			pos++
			if pos >= len(tokens) || !spdxToken.MatchString(tokens[pos]) {
				return LicenseUnknown, fmt.Errorf("invalid license exception")
			}
			if !exceptions[tokens[pos]] {
				x = LicenseUnknown
			}
			pos++
		}
		return x, nil
	}
	parseAnd = func(depth int) (LicenseClass, error) {
		x, e := parseAtom(depth)
		if e != nil {
			return x, e
		}
		for pos < len(tokens) && tokens[pos] == "AND" {
			pos++
			y, e := parseAtom(depth)
			if e != nil {
				return y, e
			}
			x = conjunction(x, y)
		}
		return x, nil
	}
	parseOr = func(depth int) (LicenseClass, error) {
		x, e := parseAnd(depth)
		if e != nil {
			return x, e
		}
		for pos < len(tokens) && tokens[pos] == "OR" {
			pos++
			y, e := parseAnd(depth)
			if e != nil {
				return y, e
			}
			x = alternative(x, y)
		}
		return x, nil
	}
	result, e := parseOr(0)
	if e != nil {
		return LicenseUnknown, e
	}
	if pos != len(tokens) {
		return LicenseUnknown, fmt.Errorf("invalid license expression")
	}
	return result, nil
}

// Approval binds an owner decision to package identity, version, edition,
// license expression and restrictions; metadata changes invalidate it.
func Approval(info Info) string {
	if info.LicenseClass == LicenseOpen {
		return ""
	}
	restrictions := append([]string(nil), info.Restrictions...)
	sort.Strings(restrictions)
	data, _ := json.Marshal(struct {
		ID, Version, License, Edition string
		Class                         LicenseClass
		Restrictions                  []string
	}{info.ID, info.Version, info.License, info.Edition, info.LicenseClass, restrictions})
	sum := sha256.Sum256(data)
	return string(info.LicenseClass) + "-approved:" + hex.EncodeToString(sum[:])
}
func Approved(info Info, approval string) bool {
	return info.LicenseClass == LicenseOpen || approval != "" && approval == Approval(info)
}
