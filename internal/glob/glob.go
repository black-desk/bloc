// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

// Package glob implements the small gitignore-like glob dialect used by bloc
// for include/exclude file filters.
//
// Patterns without a slash are matched against the file's base name. Patterns
// containing a slash are matched against the full repository-relative path
// (a leading slash is accepted and stripped). Supported syntax: '*', '?',
// '**', character classes "[...]" / "[!...]", and brace alternation "{a,b}".
package glob

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"sync"
)

// Pattern is a compiled glob.
type Pattern struct {
	res      []*regexp.Regexp
	basename bool
}

var (
	cacheMu sync.RWMutex
	cache   = map[string]*regexp.Regexp{}
)

// Compile compiles a glob pattern.
func Compile(pattern string) (*Pattern, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return nil, fmt.Errorf("empty glob pattern")
	}
	expanded := ExpandBraces(pattern)
	anchored := strings.HasPrefix(pattern, "/")
	basename := !anchored && !strings.Contains(pattern, "/")
	res := make([]*regexp.Regexp, 0, len(expanded))
	for _, p := range expanded {
		p = strings.TrimPrefix(p, "/")
		re, err := compileRaw(p)
		if err != nil {
			return nil, fmt.Errorf("invalid glob %q: %w", pattern, err)
		}
		res = append(res, re)
	}
	return &Pattern{res: res, basename: basename}, nil
}

// Match reports whether the repository-relative path matches the pattern.
func (p *Pattern) Match(name string) bool {
	if p.basename {
		name = path.Base(name)
	}
	for _, re := range p.res {
		if re.MatchString(name) {
			return true
		}
	}
	return false
}

// Match reports whether name matches pattern, compiling the pattern first.
func Match(pattern, name string) (bool, error) {
	p, err := Compile(pattern)
	if err != nil {
		return false, err
	}
	return p.Match(name), nil
}

func compileRaw(pattern string) (*regexp.Regexp, error) {
	cacheMu.RLock()
	re := cache[pattern]
	cacheMu.RUnlock()
	if re != nil {
		return re, nil
	}

	var sb strings.Builder
	sb.WriteString("^")
	for i := 0; i < len(pattern); {
		c := pattern[i]
		switch c {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				if i+2 < len(pattern) && pattern[i+2] == '/' {
					sb.WriteString(`(?:.*/)?`)
					i += 3
				} else {
					sb.WriteString(`.*`)
					i += 2
				}
			} else {
				sb.WriteString(`[^/]*`)
				i++
			}
		case '?':
			sb.WriteString(`[^/]`)
			i++
		case '[':
			j := i + 1
			if j < len(pattern) && (pattern[j] == '!' || pattern[j] == '^') {
				j++
			}
			if j < len(pattern) && pattern[j] == ']' {
				j++
			}
			for j < len(pattern) && pattern[j] != ']' {
				j++
			}
			if j >= len(pattern) {
				sb.WriteString(regexp.QuoteMeta("["))
				i++
				continue
			}
			class := pattern[i+1 : j]
			class = strings.ReplaceAll(class, `\`, `\\`)
			if strings.HasPrefix(class, "!") {
				class = "^" + class[1:]
			}
			sb.WriteString("[" + class + "]")
			i = j + 1
		default:
			sb.WriteString(regexp.QuoteMeta(string(c)))
			i++
		}
	}
	sb.WriteString("$")

	re, err := regexp.Compile(sb.String())
	if err != nil {
		return nil, err
	}
	cacheMu.Lock()
	cache[pattern] = re
	cacheMu.Unlock()
	return re, nil
}

// ExpandBraces expands top-level "{a,b}" alternations into separate patterns.
func ExpandBraces(s string) []string {
	start := -1
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth > 0 {
				depth--
				if depth == 0 && start >= 0 {
					prefix := s[:start]
					body := s[start+1 : i]
					suffix := s[i+1:]
					alts := splitAlternatives(body)
					var out []string
					for _, alt := range alts {
						out = append(out, ExpandBraces(prefix+alt+suffix)...)
					}
					return out
				}
			}
		}
	}
	return []string{s}
}

func splitAlternatives(s string) []string {
	var out []string
	depth := 0
	last := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, s[last:i])
				last = i + 1
			}
		}
	}
	return append(out, s[last:])
}
