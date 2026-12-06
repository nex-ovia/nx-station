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
// adds an allowlist when allow is non-empty, adds PII rules, and adds one rule per deny-list term.
func Config(deny, allow []string) string {
	blocks := []string{"[extend]\nuseDefault = true"}
	if al := allowlist(allow); al != "" {
		blocks = append(blocks, al)
	}
	for _, p := range piiRules {
		blocks = append(blocks, rule(p.id, p.desc, p.re))
	}

	for i, term := range uniqueTerms(deny) {
		blocks = append(blocks, rule(fmt.Sprintf("nx-deny-%d", i+1), "company term", "(?i)"+regexp.QuoteMeta(term)))
	}

	return strings.Join(blocks, "\n\n") + "\n"
}

// allowlist returns a gitleaks [allowlist] block that drops any finding whose matched text
// contains an allowed term (case-insensitive), or "" when there are no allowed terms.
// Allowed terms are never written into rule ids or descriptions.
func allowlist(allow []string) string {
	terms := uniqueTerms(allow)
	if len(terms) == 0 {
		return ""
	}
	res := make([]string, 0, len(terms))
	for _, term := range terms {
		res = append(res, tomlString("(?i)"+regexp.QuoteMeta(term)))
	}
	return "[allowlist]\ndescription = 'device allow list'\nregexTarget = 'match'\nregexes = [" + strings.Join(res, ", ") + "]"
}

// uniqueTerms trims terms, drops empty ones and case-insensitive duplicates, and keeps order.
func uniqueTerms(terms []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, term := range terms {
		term = strings.TrimSpace(term)
		key := strings.ToLower(term)
		if term == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, term)
	}
	return out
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
