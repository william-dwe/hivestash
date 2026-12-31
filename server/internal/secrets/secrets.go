// Package secrets finds passwords and keys. It reports the kind and line, never the value.
package secrets

import (
	"fmt"
	"regexp"
	"strings"
)

var rules = []struct {
	name string
	re   *regexp.Regexp
}{
	{"private key", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY( BLOCK)?-----`)},
	{"Hivestash key", regexp.MustCompile(`\bhsk_[A-Z2-7]{40,}`)},
	{"AWS access key", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"GitHub token", regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{50,})`)},
	{"API key", regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}`)},
	{"Google API key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`)},
	{"Slack token", regexp.MustCompile(`\bxox[abprs]-[0-9A-Za-z-]{10,}`)},
	{"Telegram bot token", regexp.MustCompile(`\b\d{8,10}:[A-Za-z0-9_-]{35}\b`)},
	{"JSON web token", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`)},
	{"password in URL", regexp.MustCompile(`\b[a-z][a-z0-9+.-]*://[^/\s:@]+:[^/\s@]{3,}@`)},
	{"assigned secret", regexp.MustCompile(`(?i)(password|passwd|secret|token|api[_-]?key)["']?\s*[:=]\s*["']?[^\s"'<>$\{]{8,}`)},
}

// codeCall is an assignment from a function call, such as Password: os.Getenv(...).
var codeCall = regexp.MustCompile(`[:=]\s*[A-Za-z_]\w*(\.[A-Za-z_]\w*)+\(`)

// Scan returns one finding per matching rule and line.
func Scan(data []byte) []string {
	var out []string
	for i, line := range strings.Split(string(data), "\n") {
		for _, r := range rules {
			m := r.re.FindString(line)
			if m != "" && !(r.name == "assigned secret" && codeCall.MatchString(line)) {
				out = append(out, fmt.Sprintf("line %d: possible %s", i+1, r.name))
			}
		}
	}
	return out
}
