package resources

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type cssToken struct{ kind, value string }
type cssRef struct{ value, kind string }

// A deliberately restricted token scanner, not a CSS layout parser. Escapes,
// dynamic functions and unknown at-rules/functions are rejected, so a hidden
// dependency cannot be mistaken for successful closure. Strings/comments are
// consumed as units; URLs inside them are not discovered with regex matching.
func cssDependencies(data []byte) ([]cssRef, bool, error) {
	return scanCSS(data, false)
}

// StandaloneCSS checks that concatenation cannot change a stylesheet's resource
// base or at-rule placement. It is not a consumer CSS/layout conformance check.
// The initial print-design profile admits no at-rules or resource lookups.
func StandaloneCSS(data []byte) error {
	_, _, err := scanCSS(data, true)
	return err
}

func scanCSS(data []byte, standalone bool) ([]cssRef, bool, error) {
	if len(data) > 4<<20 || !utf8.Valid(data) {
		return nil, false, fmt.Errorf("unsupported CSS size/encoding")
	}
	s := string(data)
	var tokens []cssToken
	var stack []byte
	space := func(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' }
	ident := func(b byte) bool {
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '_' || b >= 128
	}
	quoted := func(i int) (string, int, error) {
		quote := s[i]
		start := i + 1
		for i = start; i < len(s); i++ {
			if s[i] == '\\' || s[i] < 32 {
				return "", i, fmt.Errorf("unsupported CSS string escape/control")
			}
			if s[i] == quote {
				return s[start:i], i + 1, nil
			}
		}
		return "", i, fmt.Errorf("unterminated CSS string")
	}
	for i := 0; i < len(s); {
		b := s[i]
		if space(b) {
			i++
			continue
		}
		if b == 0 || b == '\\' || b < 32 {
			return nil, false, fmt.Errorf("unsupported CSS escape/control")
		}
		if strings.HasPrefix(s[i:], "/*") {
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return nil, false, fmt.Errorf("unterminated CSS comment")
			}
			i += end + 4
			continue
		}
		if b == '"' || b == '\'' {
			v, next, err := quoted(i)
			if err != nil {
				return nil, false, err
			}
			tokens = append(tokens, cssToken{"string", v})
			i = next
			continue
		}
		if ident(b) || b == '@' {
			start := i
			i++
			for i < len(s) && ident(s[i]) {
				i++
			}
			word := strings.ToLower(s[start:i])
			kind := "ident"
			if b == '@' {
				kind = "at"
			}
			if i < len(s) && s[i] == '(' {
				i++
				if word == "url" {
					for i < len(s) && space(s[i]) {
						i++
					}
					if i == len(s) {
						return nil, false, fmt.Errorf("unterminated CSS URL")
					}
					var value string
					if s[i] == '"' || s[i] == '\'' {
						var err error
						value, i, err = quoted(i)
						if err != nil {
							return nil, false, err
						}
					} else {
						start = i
						for i < len(s) && s[i] != ')' && !space(s[i]) {
							if strings.ContainsRune("\\\"'(", rune(s[i])) || s[i] < 32 {
								return nil, false, fmt.Errorf("unsupported CSS URL token")
							}
							i++
						}
						value = s[start:i]
					}
					for i < len(s) && space(s[i]) {
						i++
					}
					if i == len(s) || s[i] != ')' || value == "" {
						return nil, false, fmt.Errorf("invalid CSS URL")
					}
					i++
					tokens = append(tokens, cssToken{"url", value})
					continue
				}
				kind = "function"
				stack = append(stack, '(')
			}
			tokens = append(tokens, cssToken{kind, word})
			continue
		}
		switch b {
		case '{', '(', '[':
			stack = append(stack, b)
		case '}', ')', ']':
			want := map[byte]byte{'}': '{', ')': '(', ']': '['}[b]
			if len(stack) == 0 || stack[len(stack)-1] != want {
				return nil, false, fmt.Errorf("unbalanced CSS")
			}
			stack = stack[:len(stack)-1]
		}
		tokens = append(tokens, cssToken{"punct", string(b)})
		i++
	}
	if len(stack) > 0 {
		return nil, false, fmt.Errorf("unclosed CSS construct")
	}
	if standalone && len(tokens) > 0 && (tokens[len(tokens)-1].kind != "punct" || tokens[len(tokens)-1].value != "}") {
		return nil, false, fmt.Errorf("standalone print CSS requires complete rule blocks")
	}
	var refs []cssRef
	localFonts := false
	functions := "|rgb|rgba|hsl|hsla|hwb|lab|lch|oklab|oklch|color|color-mix|calc|min|max|clamp|linear-gradient|radial-gradient|conic-gradient|repeating-linear-gradient|repeating-radial-gradient|repeating-conic-gradient|format|tech|local|cubic-bezier|steps|nth-child|nth-of-type|not|is|where|has|supports|layer|"
	for i, t := range tokens {
		if standalone && (t.kind == "at" || t.kind == "url" || t.kind == "function" && t.value == "local") {
			return nil, false, fmt.Errorf("standalone print CSS forbids at-rules and resource lookups")
		}
		if t.kind == "function" {
			if !strings.Contains(functions, "|"+t.value+"|") {
				return nil, false, fmt.Errorf("unsupported CSS function: %s", t.value)
			}
			if t.value == "local" {
				localFonts = true
			}
		}
		if t.kind == "at" {
			if !strings.Contains("|@import|@charset|@media|@supports|@font-face|@page|@layer|@keyframes|", "|"+t.value+"|") {
				return nil, false, fmt.Errorf("unsupported CSS at-rule: %s", t.value)
			}
			if t.value == "@import" {
				if i+1 == len(tokens) || (tokens[i+1].kind != "string" && tokens[i+1].kind != "url") {
					return nil, false, fmt.Errorf("unsupported CSS import")
				}
				refs = append(refs, cssRef{tokens[i+1].value, "css"})
			}
			if t.value == "@charset" && (i+1 == len(tokens) || tokens[i+1].kind != "string" || !strings.EqualFold(tokens[i+1].value, "utf-8")) {
				return nil, false, fmt.Errorf("unsupported CSS charset")
			}
		}
		if t.kind == "url" && (i == 0 || tokens[i-1].value != "@import") {
			refs = append(refs, cssRef{t.value, "binary"})
		}
	}
	return refs, localFonts, nil
}
