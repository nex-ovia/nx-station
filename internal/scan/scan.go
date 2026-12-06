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
	path, err := writeConfig(cfg)
	if err != nil {
		return nil, err
	}
	defer removeConfig(path)

	out, err := run(input, gitleaksArgs(path)...)
	if err != nil {
		return nil, fmt.Errorf("scan: gitleaks: %w", err)
	}
	reports, err := parseReports(out)
	if err != nil {
		return nil, err
	}
	return keepFindings(reports), nil
}

// writeConfig stores cfg in a new temp file and returns its path. On failure the file is removed.
func writeConfig(cfg string) (string, error) {
	f, err := os.CreateTemp("", "nx-scan-*.toml")
	if err != nil {
		return "", fmt.Errorf("scan: config file: %w", err)
	}
	if err := writeAndClose(f, cfg); err != nil {
		_ = os.Remove(f.Name()) // a failed config file must not be left behind
		return "", fmt.Errorf("scan: config file: %w", err)
	}
	return f.Name(), nil
}

// writeAndClose writes cfg to f and closes it. The close happens even when the write
// fails, and the write error takes precedence over the close error.
func writeAndClose(f *os.File, cfg string) error {
	_, werr := f.WriteString(cfg)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// removeConfig deletes the temp config at path. Removal is best-effort: the scan result
// does not depend on it, and a leftover file is only the gitleaks config in the OS temp dir.
func removeConfig(path string) {
	_ = os.Remove(path)
}

// gitleaksArgs returns the gitleaks arguments that scan stdin with the config at cfgPath
// and report JSON to stdout.
func gitleaksArgs(cfgPath string) []string {
	return []string{
		"stdin", "--config", cfgPath,
		"--report-format", "json", "--report-path", "-",
		"--no-banner", "--log-level", "error", "--exit-code", "0",
	}
}

// parseReports decodes gitleaks JSON output. Empty or "null" output yields no reports.
func parseReports(out []byte) ([]report, error) {
	text := strings.TrimSpace(string(out))
	if text == "" || text == "null" {
		return nil, nil
	}
	var reports []report
	if err := json.Unmarshal([]byte(text), &reports); err != nil {
		return nil, fmt.Errorf("scan: parse report: %w", err)
	}
	return reports, nil
}

// keepFindings converts reports to Findings in order, dropping nx-pii-card matches that fail Luhn.
func keepFindings(reports []report) []Finding {
	var findings []Finding
	for _, r := range reports {
		if r.RuleID == "nx-pii-card" && !luhn(r.Match) {
			continue
		}
		findings = append(findings, Finding{Rule: r.RuleID, Line: r.StartLine})
	}
	return findings
}

// luhn reports whether the digits in s (spaces and dashes ignored) form a 13-19 digit number passing the Luhn check.
func luhn(s string) bool {
	digits, ok := digitsOf(s)
	return ok && checksum(digits)
}

// digitsOf returns the digits in s, ignoring spaces and dashes. ok is false when s holds
// any other character or the digit count is outside 13-19.
func digitsOf(s string) (digits []int, ok bool) {
	for _, c := range s {
		switch {
		case c >= '0' && c <= '9':
			digits = append(digits, int(c-'0'))
		case c == ' ' || c == '-':
		default:
			return nil, false
		}
	}
	return digits, len(digits) >= 13 && len(digits) <= 19
}

// checksum reports whether digits pass the Luhn check: every second digit from the right is doubled.
func checksum(digits []int) bool {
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
