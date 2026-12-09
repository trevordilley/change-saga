package server

// This is a CSS token scanner, not a stylesheet parser or import graph. It
// records only URL value spans in @font-face src declarations; every other byte
// (including comments, import conditions and image URLs) is left alone.
import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

type staticCSSURL struct {
	start, end int
	value      string
}

func cssSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }
func cssName(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c >= 128
}
func cssHex(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }
func cssEscape(s string, i int) (string, int) {
	i++
	if i >= len(s) {
		return "", i
	}
	if s[i] == '\n' || s[i] == '\f' {
		return "", i + 1
	}
	if s[i] == '\r' {
		i++
		if i < len(s) && s[i] == '\n' {
			i++
		}
		return "", i
	}
	if cssHex(s[i]) {
		start := i
		for i < len(s) && i-start < 6 && cssHex(s[i]) {
			i++
		}
		n, _ := strconv.ParseUint(s[start:i], 16, 32)
		if n == 0 || n > utf8.MaxRune || n >= 0xd800 && n <= 0xdfff {
			n = 0xfffd
		}
		if i < len(s) && cssSpace(s[i]) {
			if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			i++
		}
		return string(rune(n)), i
	}
	_, n := utf8.DecodeRuneInString(s[i:])
	return s[i : i+n], i + n
}
func cssIdent(s string, i int) (string, int) {
	var b strings.Builder
	for i < len(s) {
		if cssName(s[i]) {
			b.WriteByte(s[i])
			i++
		} else if s[i] == '\\' && i+1 < len(s) && !cssSpace(s[i+1]) {
			v, n := cssEscape(s, i)
			b.WriteString(v)
			i = n
		} else {
			break
		}
	}
	return b.String(), i
}
func cssString(s string, i int) (string, int, bool) {
	quote := s[i]
	i++
	var b strings.Builder
	for i < len(s) {
		if s[i] == quote {
			return b.String(), i + 1, true
		}
		if s[i] == '\n' || s[i] == '\r' || s[i] == '\f' {
			return "", i, false
		}
		if s[i] == '\\' {
			v, n := cssEscape(s, i)
			b.WriteString(v)
			i = n
		} else {
			b.WriteByte(s[i])
			i++
		}
	}
	return "", i, false
}
func cssTrivia(s string, i int) int {
	for i < len(s) {
		if cssSpace(s[i]) {
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "/*") {
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return len(s)
			}
			i += end + 4
			continue
		}
		break
	}
	return i
}
func cssURL(s string, i int) (staticCSSURL, int, bool) {
	// i is just after the opening parenthesis of a url() function token.
	i = cssTrivia(s, i)
	start := i
	if i >= len(s) {
		return staticCSSURL{}, i, false
	}
	if s[i] == '\'' || s[i] == '"' {
		value, end, ok := cssString(s, i)
		if !ok {
			return staticCSSURL{}, end, false
		}
		close := cssTrivia(s, end)
		if close >= len(s) || s[close] != ')' {
			return staticCSSURL{}, close, false
		}
		return staticCSSURL{start + 1, end - 1, value}, close + 1, true
	}
	var b strings.Builder
	for i < len(s) {
		if s[i] == ')' {
			return staticCSSURL{start, i, b.String()}, i + 1, true
		}
		if cssSpace(s[i]) {
			end := i
			i = cssTrivia(s, i)
			if i < len(s) && s[i] == ')' {
				return staticCSSURL{start, end, b.String()}, i + 1, true
			}
			return staticCSSURL{}, i, false
		}
		if s[i] == '"' || s[i] == '\'' || s[i] == '(' || s[i] < 32 || s[i] == 127 {
			return staticCSSURL{}, i + 1, false
		}
		if s[i] == '\\' {
			if i+1 >= len(s) || cssSpace(s[i+1]) {
				return staticCSSURL{}, i + 1, false
			}
			v, n := cssEscape(s, i)
			b.WriteString(v)
			i = n
		} else {
			b.WriteByte(s[i])
			i++
		}
	}
	return staticCSSURL{}, i, false
}
func staticCSSFontURLs(s string) []staticCSSURL {
	type block struct {
		face     bool
		property string
		value    bool
	}
	stack := []block{}
	pendingFace := false
	var out []staticCSSURL
	for i := 0; i < len(s); {
		next := cssTrivia(s, i)
		if next != i {
			i = next
			continue
		}
		c := s[i]
		if c == '"' || c == '\'' {
			_, n, _ := cssString(s, i)
			if n <= i {
				n = i + 1
			}
			i = n
			continue
		}
		if c == '@' {
			name, n := cssIdent(s, i+1)
			pendingFace = strings.EqualFold(name, "font-face")
			i = n
			continue
		}
		if cssName(c) || c == '\\' {
			name, n := cssIdent(s, i)
			if n == i {
				i++
				continue
			}
			if n < len(s) && s[n] == '(' {
				if strings.EqualFold(name, "url") {
					u, end, ok := cssURL(s, n+1)
					if ok {
						if len(stack) > 0 {
							b := stack[len(stack)-1]
							if b.face && b.value && b.property == "src" {
								out = append(out, u)
							}
						}
						i = end
						continue
					}
				}
			} else if len(stack) > 0 && !stack[len(stack)-1].value {
				stack[len(stack)-1].property = strings.ToLower(name)
			}
			i = n
			continue
		}
		switch c {
		case '{':
			stack = append(stack, block{face: pendingFace})
			pendingFace = false
		case '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			pendingFace = false
		case ':':
			if len(stack) > 0 {
				stack[len(stack)-1].value = true
			}
		case ';':
			if len(stack) > 0 {
				stack[len(stack)-1].property = ""
				stack[len(stack)-1].value = false
			}
			pendingFace = false
		}
		i++
	}
	return out
}
func staticCSSReplace(s string, replace func(string) (string, error)) (string, error) {
	var out strings.Builder
	last := 0
	for _, u := range staticCSSFontURLs(s) {
		v, err := replace(u.value)
		if err != nil {
			return "", fmt.Errorf("font URL %q: %w", u.value, err)
		}
		if v == u.value {
			continue
		}
		out.WriteString(s[last:u.start])
		out.WriteString(v)
		last = u.end
	}
	if last == 0 {
		return s, nil
	}
	out.WriteString(s[last:])
	return out.String(), nil
}
