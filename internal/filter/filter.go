// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

// Package filter implements file path and language allow/deny lists.
package filter

import (
	"fmt"
	"strings"

	"github.com/black-desk/bloc/internal/glob"
)

// Options configures a Filter.
type Options struct {
	Include      []string
	Exclude      []string
	FilesFrom    []string
	IncludeLangs []string
	ExcludeLangs []string
}

// Filter decides whether repository-relative file paths and cloc languages
// should be included in the analysis.
type Filter struct {
	filesFrom    map[string]struct{}
	include      []*glob.Pattern
	exclude      []*glob.Pattern
	includeLangs map[string]struct{}
	excludeLangs map[string]struct{}
}

// New compiles the filter options.
func New(opts Options) (*Filter, error) {
	f := &Filter{}

	if len(opts.FilesFrom) > 0 {
		f.filesFrom = make(map[string]struct{}, len(opts.FilesFrom))
		for _, p := range opts.FilesFrom {
			p = normalizePath(p)
			if p != "" {
				f.filesFrom[p] = struct{}{}
			}
		}
	}

	for _, pat := range opts.Include {
		p, err := glob.Compile(pat)
		if err != nil {
			return nil, fmt.Errorf("include pattern %q: %w", pat, err)
		}
		f.include = append(f.include, p)
	}
	for _, pat := range opts.Exclude {
		p, err := glob.Compile(pat)
		if err != nil {
			return nil, fmt.Errorf("exclude pattern %q: %w", pat, err)
		}
		f.exclude = append(f.exclude, p)
	}

	if len(opts.IncludeLangs) > 0 {
		f.includeLangs = make(map[string]struct{}, len(opts.IncludeLangs))
		for _, l := range opts.IncludeLangs {
			l = strings.ToLower(strings.TrimSpace(l))
			if l != "" {
				f.includeLangs[l] = struct{}{}
			}
		}
	}
	if len(opts.ExcludeLangs) > 0 {
		f.excludeLangs = make(map[string]struct{}, len(opts.ExcludeLangs))
		for _, l := range opts.ExcludeLangs {
			l = strings.ToLower(strings.TrimSpace(l))
			if l != "" {
				f.excludeLangs[l] = struct{}{}
			}
		}
	}

	return f, nil
}

// MatchPath reports whether a repository-relative path passes all path filters.
func (f *Filter) MatchPath(relPath string) bool {
	p := normalizePath(relPath)

	if len(f.filesFrom) > 0 {
		if _, ok := f.filesFrom[p]; !ok {
			return false
		}
	}

	if len(f.include) > 0 {
		matched := false
		for _, pat := range f.include {
			if pat.Match(p) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	for _, pat := range f.exclude {
		if pat.Match(p) {
			return false
		}
	}

	return true
}

// MatchLang reports whether a cloc language name passes language filters.
func (f *Filter) MatchLang(lang string) bool {
	l := strings.ToLower(strings.TrimSpace(lang))
	if len(f.includeLangs) > 0 {
		if _, ok := f.includeLangs[l]; !ok {
			return false
		}
	}
	if len(f.excludeLangs) > 0 {
		if _, ok := f.excludeLangs[l]; ok {
			return false
		}
	}
	return true
}

func normalizePath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.ReplaceAll(p, "\\", "/")
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	p = strings.TrimPrefix(p, "/")
	return p
}
