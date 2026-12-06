// Package scan checks text for secrets, PII and company terms before it leaves the device.
package scan

import (
	"fmt"
	"regexp"
	"strings"
)

type piiRule struct {
	id, desc, re string
}

var piiRules = []piiRule{
	{"nx-pii-email", "email address", `[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`},
	{"nx-pii-phone", "phone number", `(?:\+\d{1,3}[ .-]?)?(?:\(\d{3}\)[ .-]?|\b\d{3}[ .-])\d{3}[ .-]\d{4}\b`},
	{"nx-pii-ssn", "US social security number", `\b\d{3}-\d{2}-\d{4}\b`},
	{"nx-pii-card", "payment card number", `\b(?:\d[ -]?){13,16}\b`},
	{"nx-pii-ipv4", "IPv4 address", `\b(?:\d{1,3}\.){3}\d{1,3}\b`},
}

// Config returns a gitleaks v8 config (TOML text) that extends the default rules,
// adds PII rules, and adds one rule per deny-list term.
func Config(denylist []string) string {
	blocks := []string{"[extend]\nuseDefault = true"}
	for _, p := range piiRules {
		blocks = append(blocks, rule(p.id, p.desc, p.re))
	}

	seen := map[string]bool{}
	n := 0
	for _, term := range denylist {
		term = strings.TrimSpace(term)
		key := strings.ToLower(term)
		if term == "" || seen[key] {
			continue
		}
		seen[key] = true
		n++
		blocks = append(blocks, rule(fmt.Sprintf("nx-deny-%d", n), "company term", "(?i)"+regexp.QuoteMeta(term)))
	}

	return strings.Join(blocks, "\n\n") + "\n"
}

func rule(id, desc, re string) string {
	return fmt.Sprintf("[[rules]]\nid = '%s'\ndescription = '%s'\nregex = %s", id, desc, tomlString(re))
}

// tomlString emits a TOML multi-line literal string so backslashes survive. A term that
// ends in an apostrophe or contains three apostrophes in a row cannot be a literal, so it
// falls back to a basic string.
// ponytail: fallback escapes only \ " and common whitespace; other control chars are not handled.
func tomlString(s string) string {
	if !strings.Contains(s, "'''") && !strings.HasSuffix(s, "'") {
		return "'''" + s + "'''"
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}
