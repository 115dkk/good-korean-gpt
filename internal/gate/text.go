package gate

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type finding struct{ Quote, Rule, Fix string }

func space(r rune) bool     { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f }
func strip(s string) string { return strings.TrimFunc(s, space) }
func newlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// splitlines는 마지막 줄바꿈 뒤에 빈 줄을 붙이지 않는다.
func splitLines(s string) []string {
	var lines []string
	start := 0
	for i, r := range s {
		switch r {
		case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			if r != '\n' || i == 0 || s[i-1] != '\r' {
				lines = append(lines, s[start:i])
			}
			start = i + utf8.RuneLen(r)
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func hangul(s string) bool {
	for _, r := range s {
		if '가' <= r && r <= '힣' || 'ㄱ' <= r && r <= 'ㆎ' || 'ᄀ' <= r && r <= 'ᇿ' {
			return true
		}
	}
	return false
}

func dashFindings(lines []string) []finding {
	var out []finding
	for _, line := range lines {
		i := strings.IndexAny(line, "\u2014\u2015")
		if i < 0 || !hangul(line) {
			continue
		}
		pos := utf8.RuneCountInString(line[:i])
		r := []rune(line)
		quote := strip(string(r[max(0, pos-12):min(len(r), pos+13)]))
		out = append(out, finding{quote, dashRule, dashFix})
	}
	return out
}

func fenceMarker(line string) string {
	s := strings.TrimLeft(line, " ")
	if len(line)-len(s) > 3 || len(s) < 3 || (s[0] != '`' && s[0] != '~') {
		return ""
	}
	n := 1
	for n < len(s) && s[n] == s[0] {
		n++
	}
	if n < 3 {
		return ""
	}
	return s[:n]
}

func dropFences(text string) string {
	var out []string
	fence := ""
	for _, line := range strings.Split(newlines(text), "\n") {
		marker := fenceMarker(line)
		switch {
		case fence == "" && marker == "":
			out = append(out, line)
		case fence == "":
			fence = marker
			out = append(out, "[코드 블록]")
		case strings.HasPrefix(marker, fence) && strip(line) == marker:
			fence = ""
		}
	}
	return strings.Join(out, "\n")
}

func withoutInline(line string) string {
	var b strings.Builder
	for {
		before, rest, ok := strings.Cut(line, "`")
		if !ok {
			break
		}
		_, after, ok := strings.Cut(rest, "`")
		if !ok {
			break
		}
		b.WriteString(before)
		b.WriteByte(' ')
		line = after
	}
	b.WriteString(line)
	return b.String()
}

func replyText(text string) (string, []finding) {
	body := dropFences(text)
	var plain []string
	for _, line := range strings.Split(body, "\n") {
		line = withoutInline(line)
		s := strings.TrimLeftFunc(line, space)
		if strings.HasPrefix(s, ">") && utf8.RuneCountInString(line[:len(line)-len(s)]) <= 3 {
			continue
		}
		plain = append(plain, line)
	}
	return body, dashFindings(plain)
}
