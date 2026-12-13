// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

// Package blame parses `git blame --porcelain` output and matches author email
// domains.
package blame

import (
	"bufio"
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

// LineAttr is the git blame attribution for a single line.
type LineAttr struct {
	Commit   string
	Email    string
	Boundary bool
}

type commitMeta struct {
	email    string
	boundary bool
}

// ParsePorcelain parses `git blame --porcelain` output into one LineAttr per
// line in the file, in line order.
func ParsePorcelain(data []byte) ([]LineAttr, error) {
	if len(data) == 0 {
		return nil, nil
	}

	sc := bufio.NewScanner(bytes.NewReader(data))
	// Allow long source lines (up to 4 MiB).
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)

	commits := make(map[string]*commitMeta)
	var attrs []LineAttr
	var curCommit string
	var curMeta *commitMeta

	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "\t") {
			if curCommit == "" {
				return nil, fmt.Errorf("unexpected content line before commit header")
			}
			attrs = append(attrs, LineAttr{
				Commit:   curCommit,
				Email:    curMeta.email,
				Boundary: curMeta.boundary,
			})
			curCommit = ""
			curMeta = nil
			continue
		}

		if curCommit == "" {
			fields := strings.Fields(line)
			if len(fields) < 3 || !isHexSHA(fields[0]) {
				return nil, fmt.Errorf("invalid porcelain header: %q", line)
			}
			curCommit = fields[0]
			m, ok := commits[curCommit]
			if !ok {
				m = &commitMeta{}
				commits[curCommit] = m
			}
			curMeta = m
			continue
		}

		if strings.HasPrefix(line, "author-mail ") {
			curMeta.email = normalizeEmail(strings.TrimPrefix(line, "author-mail "))
		} else if line == "boundary" {
			curMeta.boundary = true
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return attrs, nil
}

func isHexSHA(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func normalizeEmail(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "<")
	s = strings.TrimSuffix(s, ">")
	return strings.ToLower(strings.TrimSpace(s))
}

// EmailMatcher checks whether an author email matches any configured pattern.
// Patterns are case-insensitive globs ('*' and '?') matched against the full
// email address (e.g. "alice@corp.com", "*@corp.com", "*@*.corp.com").
// A shorthand starting with '@' (e.g. "@corp.com") is treated as "*@corp.com".
type EmailMatcher struct {
	regexps []*regexp.Regexp
}

// NewEmailMatcher compiles a list of email patterns.
func NewEmailMatcher(patterns []string) *EmailMatcher {
	m := &EmailMatcher{}
	seen := make(map[string]struct{}, len(patterns))
	for _, p := range patterns {
		p = NormalizePattern(p)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		re := regexp.MustCompile("^" + GlobToERE(p) + "$")
		m.regexps = append(m.regexps, re)
	}
	return m
}

// MatchEmail reports whether email matches any configured pattern.
func (m *EmailMatcher) MatchEmail(email string) bool {
	email = normalizeEmail(email)
	if email == "" {
		return false
	}
	for _, re := range m.regexps {
		if re.MatchString(email) {
			return true
		}
	}
	return false
}

// NormalizePattern cleans an email pattern and expands leading '@' shorthand.
func NormalizePattern(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	p = strings.TrimPrefix(p, "<")
	p = strings.TrimSuffix(p, ">")
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "@") {
		p = "*" + p
	}
	return p
}

// GlobToERE converts a simple email glob ('*' and '?') to an Extended Regular
// Expression fragment (without anchors).
func GlobToERE(pat string) string {
	var sb strings.Builder
	for i := 0; i < len(pat); i++ {
		switch pat[i] {
		case '*':
			sb.WriteString("[^<>]*")
		case '?':
			sb.WriteString("[^<>]")
		default:
			sb.WriteString(regexp.QuoteMeta(string(pat[i])))
		}
	}
	return sb.String()
}
