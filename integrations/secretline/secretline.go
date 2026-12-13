// Package secretline tells whether one line of text holds a value that looks
// like a secret: a known token format, a literal URL password, a long
// base64 or mixed-class value, or a secret-named key assigned 8 or more
// characters. It reads only the line; hive doctor and the local facts hook
// use it to keep such lines out of reports and model context.
package secretline

import (
	"math"
	"regexp"
	"strings"
)

var (
	secretTokenSplitter    = regexp.MustCompile(`[\s|,;]+`)
	secretFlagKeyRegexp    = regexp.MustCompile(`(?i)(?:secret|token|password|passwd|pwd|api[_-]?key|apikey|credential|auth|bearer|private[_-]?key|client[_-]?secret)`)
	base64TokenRegexp      = regexp.MustCompile(`^[A-Za-z0-9+/]{20,}={0,2}$`)
	pathWordRegexp         = regexp.MustCompile(`^(?:[a-z0-9]{3,}|[A-Z][a-z]{2,})$`)
	knownSecretTokenRegexp = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{20,}|(?:AKIA|ASIA)[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{35}|xox[baprs]-[A-Za-z0-9-]{10,}|sk-(?:ant-|proj-|live-)?[A-Za-z0-9_-]{20,})\b|-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----`)
)

// urlPassword returns the password of a URL's userinfo: the authority ends at
// the first / and the userinfo at its last @, so a password may hold @.
func urlPassword(tok string) string {
	_, rest, ok := strings.Cut(tok, "://")
	if !ok {
		return ""
	}
	authority, _, _ := strings.Cut(rest, "/")
	at := strings.LastIndexByte(authority, '@')
	if at < 0 {
		return ""
	}
	_, password, _ := strings.Cut(authority[:at], ":")
	return password
}

// isLiteralSecretValue reports whether a URL password is written out rather
// than a placeholder such as $VAR or <password> or a short default word such
// as postgres: 12 or more characters of at least two character classes.
func isLiteralSecretValue(v string) bool {
	if len(v) < 12 || strings.HasPrefix(v, "$") || (strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">")) {
		return false
	}
	classes := 0
	for _, class := range []string{"abcdefghijklmnopqrstuvwxyz", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "0123456789"} {
		if strings.ContainsAny(v, class) {
			classes++
		}
	}
	if strings.IndexFunc(v, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) >= 0 {
		classes++
	}
	return classes >= 2
}

// isBase64Secret reports a base64 value whose / would otherwise split it into
// pieces too short to judge; a relative path has a lowercase word among its parts.
func isBase64Secret(tok string) bool {
	if !base64TokenRegexp.MatchString(tok) || !isMixedClassSecret(tok) {
		return false
	}
	for _, part := range strings.Split(tok, "/") {
		if pathWordRegexp.MatchString(part) {
			return false
		}
	}
	return true
}

func shannonEntropy(s string) float64 {
	if len(s) == 0 {
		return 0
	}
	counts := make(map[byte]int, 32)
	for i := 0; i < len(s); i++ {
		counts[s[i]]++
	}
	n := float64(len(s))
	var ent float64
	for _, c := range counts {
		p := float64(c) / n
		ent -= p * math.Log2(p)
	}
	return ent
}

func isMixedClassSecret(val string) bool {
	if len(val) < 20 {
		return false
	}
	var hasLower, hasUpper, hasDigit, hasSym bool
	for i := 0; i < len(val); i++ {
		b := val[i]
		switch {
		case b >= 'a' && b <= 'z':
			hasLower = true
		case b >= 'A' && b <= 'Z':
			hasUpper = true
		case b >= '0' && b <= '9':
			hasDigit = true
		default:
			hasSym = true
		}
	}
	classes := 0
	for _, has := range []bool{hasLower, hasUpper, hasDigit, hasSym} {
		if has {
			classes++
		}
	}
	return classes >= 3 && shannonEntropy(val) >= 3.3
}

func Contains(line string) bool {
	if knownSecretTokenRegexp.MatchString(line) {
		return true
	}
	for _, raw := range secretTokenSplitter.Split(line, -1) {
		tok := strings.Trim(raw, "'\"`()[]{}")
		if isLiteralSecretValue(urlPassword(tok)) {
			return true
		}
		if tok == "" || strings.HasPrefix(tok, "http://") || strings.HasPrefix(tok, "https://") ||
			strings.HasPrefix(tok, "engram:") || strings.HasPrefix(tok, "arn:") ||
			strings.HasPrefix(tok, "git@") || strings.HasPrefix(tok, "ssh://") ||
			strings.HasPrefix(tok, "op://") || strings.HasPrefix(tok, "/") ||
			strings.HasPrefix(tok, "~/") || strings.HasPrefix(tok, "./") {
			continue
		}
		if isBase64Secret(tok) {
			return true
		}
		if eq := strings.IndexByte(tok, '='); eq > 0 {
			k, v := tok[:eq], strings.Trim(tok[eq+1:], "'\"`")
			if v == "" || strings.HasPrefix(v, "$") || (strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">")) {
				continue
			}
			if secretFlagKeyRegexp.MatchString(k) && len(v) >= 8 {
				return true
			}
			tok = v
		}
		for _, sub := range strings.FieldsFunc(tok, func(r rune) bool {
			return r == ':' || r == '/' || r == '@' || r == '.'
		}) {
			if isMixedClassSecret(sub) {
				return true
			}
		}
	}
	return false
}
