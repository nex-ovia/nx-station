package scan

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Runner runs gitleaks with args, feeding stdin, and returns its stdout.
type Runner func(stdin []byte, args ...string) ([]byte, error)

// Finding is one blocked match. It never holds the matched text.
type Finding struct {
	Rule string // gitleaks rule id
	Line int    // 1-based line in the input
}

// report is the subset of a gitleaks finding we read. Secret is deliberately
// not decoded, so matched text cannot reach a Finding, an error, or a log.
type report struct {
	RuleID    string `json:"RuleID"`
	StartLine int    `json:"StartLine"`
	Match     string `json:"Match"`
}

// Scan writes cfg to a temp file (removed before return), runs gitleaks via run on input,
// and returns findings in gitleaks order, dropping nx-pii-card matches that fail Luhn.
// Empty or "null" output means no findings.
func Scan(input []byte, cfg string, run Runner) ([]Finding, error) {
	f, err := os.CreateTemp("", "nx-scan-*.toml")
	if err != nil {
		return nil, fmt.Errorf("scan: config file: %w", err)
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(cfg); err != nil {
		f.Close()
		return nil, fmt.Errorf("scan: config file: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("scan: config file: %w", err)
	}

	out, err := run(input,
		"stdin", "--config", f.Name(),
		"--report-format", "json", "--report-path", "-",
		"--no-banner", "--log-level", "error", "--exit-code", "0")
	if err != nil {
		return nil, fmt.Errorf("scan: gitleaks: %w", err)
	}

	text := strings.TrimSpace(string(out))
	if text == "" || text == "null" {
		return nil, nil
	}
	var reports []report
	if err := json.Unmarshal([]byte(text), &reports); err != nil {
		return nil, fmt.Errorf("scan: parse report: %w", err)
	}

	var findings []Finding
	for _, r := range reports {
		if r.RuleID == "nx-pii-card" && !luhn(r.Match) {
			continue
		}
		findings = append(findings, Finding{Rule: r.RuleID, Line: r.StartLine})
	}
	return findings, nil
}

// luhn reports whether the digits in s (spaces and dashes ignored) form a 13-19 digit number passing the Luhn check.
func luhn(s string) bool {
	var digits []int
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			digits = append(digits, int(c-'0'))
		case c == ' ' || c == '-':
		default:
			return false
		}
	}
	if len(digits) < 13 || len(digits) > 19 {
		return false
	}
	sum := 0
	for i := range digits {
		d := digits[len(digits)-1-i]
		if i%2 == 1 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}
