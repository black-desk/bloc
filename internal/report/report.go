// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

// Package report aggregates per-file self-developed line counts and renders
// text, JSON, and CSV reports.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
)

// Header contains run metadata shown at the top of reports.
type Header struct {
	Repo                 string   `json:"repo"`
	Ref                  string   `json:"ref"`
	Commit               string   `json:"commit"`
	Authors              []string `json:"authors"`
	Engine               string   `json:"engine"`
	IgnoreRevsCount      int      `json:"ignore_revs_count"`
	ExcludedCommitsCount int      `json:"excluded_commits_count"`
}

// FileRow holds counts for a single file.
type FileRow struct {
	Path        string  `json:"path"`
	Language    string  `json:"language"`
	Blank       int     `json:"blank"`
	Comment     int     `json:"comment"`
	Code        int     `json:"code"`
	SelfBlank   int     `json:"self_blank"`
	SelfComment int     `json:"self_comment"`
	SelfCode    int     `json:"self_code"`
	SelfTotal   int     `json:"self_total"`
	TotalLines  int     `json:"total_lines"`
	SelfPct     float64 `json:"self_pct"`
	CodeSelfPct float64 `json:"code_self_pct"`
}

// LangRow holds aggregated counts for a language (or the overall total).
type LangRow struct {
	Language    string  `json:"language"`
	Files       int     `json:"files"`
	Blank       int     `json:"blank"`
	Comment     int     `json:"comment"`
	Code        int     `json:"code"`
	SelfBlank   int     `json:"self_blank"`
	SelfComment int     `json:"self_comment"`
	SelfCode    int     `json:"self_code"`
	SelfTotal   int     `json:"self_total"`
	TotalLines  int     `json:"total_lines"`
	SelfPct     float64 `json:"self_pct"`
	CodeSelfPct float64 `json:"code_self_pct"`
}

// AuthorRow holds aggregated self-developed counts for a single matched author.
type AuthorRow struct {
	Author     string  `json:"author"`
	Files      int     `json:"files"`
	Blank      int     `json:"blank"`
	Comment    int     `json:"comment"`
	Code       int     `json:"code"`
	TotalLines int     `json:"total_lines"`
	SelfPct    float64 `json:"self_pct"`
	CodePct    float64 `json:"code_pct"`
}

// Diagnostics captures non-fatal notes about the run.
type Diagnostics struct {
	IgnoredRevisionLines int      `json:"ignored_revision_lines"`
	ExcludedCommitLines  int      `json:"excluded_commit_lines"`
	Warnings             []string `json:"warnings,omitempty"`
}

// Report is the complete aggregated output.
type Report struct {
	Header      Header      `json:"header"`
	Languages   []LangRow   `json:"languages"`
	Total       LangRow     `json:"total"`
	Files       []FileRow   `json:"files,omitempty"`
	Authors     []AuthorRow `json:"authors,omitempty"`
	Diagnostics Diagnostics `json:"diagnostics"`
}

// Build aggregates file rows into a Report.
func Build(hdr Header, files []FileRow, authors []AuthorRow, diag Diagnostics, includeFiles bool) *Report {
	byLang := make(map[string]*LangRow)
	total := LangRow{Language: "SUM"}

	outFiles := make([]FileRow, len(files))
	for i, f := range files {
		f.SelfTotal = f.SelfBlank + f.SelfComment + f.SelfCode
		f.TotalLines = f.Blank + f.Comment + f.Code
		f.SelfPct = pct(f.SelfTotal, f.TotalLines)
		f.CodeSelfPct = pct(f.SelfCode, f.Code)
		outFiles[i] = f

		lr, ok := byLang[f.Language]
		if !ok {
			lr = &LangRow{Language: f.Language}
			byLang[f.Language] = lr
		}
		lr.Files++
		lr.Blank += f.Blank
		lr.Comment += f.Comment
		lr.Code += f.Code
		lr.SelfBlank += f.SelfBlank
		lr.SelfComment += f.SelfComment
		lr.SelfCode += f.SelfCode

		total.Files++
		total.Blank += f.Blank
		total.Comment += f.Comment
		total.Code += f.Code
		total.SelfBlank += f.SelfBlank
		total.SelfComment += f.SelfComment
		total.SelfCode += f.SelfCode
	}

	langs := make([]LangRow, 0, len(byLang))
	for _, lr := range byLang {
		lr.SelfTotal = lr.SelfBlank + lr.SelfComment + lr.SelfCode
		lr.TotalLines = lr.Blank + lr.Comment + lr.Code
		lr.SelfPct = pct(lr.SelfTotal, lr.TotalLines)
		lr.CodeSelfPct = pct(lr.SelfCode, lr.Code)
		langs = append(langs, *lr)
	}
	sort.Slice(langs, func(i, j int) bool {
		if langs[i].Code != langs[j].Code {
			return langs[i].Code > langs[j].Code
		}
		return langs[i].Language < langs[j].Language
	})

	total.SelfTotal = total.SelfBlank + total.SelfComment + total.SelfCode
	total.TotalLines = total.Blank + total.Comment + total.Code
	total.SelfPct = pct(total.SelfTotal, total.TotalLines)
	total.CodeSelfPct = pct(total.SelfCode, total.Code)

	r := &Report{
		Header:      hdr,
		Languages:   langs,
		Total:       total,
		Diagnostics: diag,
	}
	if includeFiles {
		sort.Slice(outFiles, func(i, j int) bool {
			if outFiles[i].Code != outFiles[j].Code {
				return outFiles[i].Code > outFiles[j].Code
			}
			return outFiles[i].Path < outFiles[j].Path
		})
		r.Files = outFiles
	}
	if len(authors) > 0 {
		outAuthors := make([]AuthorRow, len(authors))
		for i, a := range authors {
			a.TotalLines = a.Blank + a.Comment + a.Code
			a.SelfPct = pct(a.TotalLines, total.TotalLines)
			a.CodePct = pct(a.Code, total.Code)
			outAuthors[i] = a
		}
		sort.Slice(outAuthors, func(i, j int) bool {
			if outAuthors[i].Code != outAuthors[j].Code {
				return outAuthors[i].Code > outAuthors[j].Code
			}
			return outAuthors[i].Author < outAuthors[j].Author
		})
		r.Authors = outAuthors
	}
	return r
}

// WriteText writes a human-readable cloc-style table.
func WriteText(w io.Writer, r *Report, byFile bool) error {
	shortCommit := r.Header.Commit
	if len(shortCommit) > 12 {
		shortCommit = shortCommit[:12]
	}
	fmt.Fprintf(w, "bloc | repo=%s ref=%s (%s) engine=%s\n",
		r.Header.Repo, r.Header.Ref, shortCommit, r.Header.Engine)
	fmt.Fprintf(w, "authors=%s", strings.Join(r.Header.Authors, ","))
	if r.Header.IgnoreRevsCount > 0 {
		fmt.Fprintf(w, " | ignore_revs=%d", r.Header.IgnoreRevsCount)
	}
	if r.Header.ExcludedCommitsCount > 0 {
		fmt.Fprintf(w, " | excluded_commits=%d", r.Header.ExcludedCommitsCount)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w)

	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', tabwriter.AlignRight)
	if byFile {
		fmt.Fprintln(tw, "File\tLang\tCode\tComm\tBlank\tOCode\tOComm\tOBlank\tOwn%\t")
		fmt.Fprintln(tw, "----\t----\t----\t----\t-----\t-----\t-----\t------\t----\t")
		for _, f := range r.Files {
			fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%.1f%%\t\n",
				f.Path, truncStr(f.Language, 18), f.Code, f.Comment, f.Blank, f.SelfCode, f.SelfComment, f.SelfBlank, f.CodeSelfPct)
		}
		fmt.Fprintln(tw, "----\t----\t----\t----\t-----\t-----\t-----\t------\t----\t")
		fmt.Fprintf(tw, "SUM (%d files)\t\t%d\t%d\t%d\t%d\t%d\t%d\t%.1f%%\t\n",
			r.Total.Files, r.Total.Code, r.Total.Comment, r.Total.Blank,
			r.Total.SelfCode, r.Total.SelfComment, r.Total.SelfBlank, r.Total.CodeSelfPct)
	} else {
		fmt.Fprintln(tw, "Lang\tFiles\tCode\tComm\tBlank\tOCode\tOComm\tOBlank\tOwn%\t")
		fmt.Fprintln(tw, "----\t-----\t----\t----\t-----\t-----\t-----\t------\t----\t")
		for _, l := range r.Languages {
			fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%.1f%%\t\n",
				truncStr(l.Language, 18), l.Files, l.Code, l.Comment, l.Blank, l.SelfCode, l.SelfComment, l.SelfBlank, l.CodeSelfPct)
		}
		fmt.Fprintln(tw, "----\t-----\t----\t----\t-----\t-----\t-----\t------\t----\t")
		fmt.Fprintf(tw, "SUM\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%.1f%%\t\n",
			r.Total.Files, r.Total.Code, r.Total.Comment, r.Total.Blank,
			r.Total.SelfCode, r.Total.SelfComment, r.Total.SelfBlank, r.Total.CodeSelfPct)
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	if len(r.Authors) > 0 {
		fmt.Fprintln(w)
		atw := tabwriter.NewWriter(w, 0, 4, 2, ' ', tabwriter.AlignRight)
		fmt.Fprintln(atw, "Author\tFiles\tCode\tComm\tBlank\tTotal\tOwn%\t")
		fmt.Fprintln(atw, "------\t-----\t----\t----\t-----\t-----\t----\t")
		for _, a := range r.Authors {
			fmt.Fprintf(atw, "%s\t%d\t%d\t%d\t%d\t%d\t%.1f%%\t\n",
				a.Author, a.Files, a.Code, a.Comment, a.Blank, a.TotalLines, a.CodePct)
		}
		if err := atw.Flush(); err != nil {
			return err
		}
	}

	if r.Diagnostics.IgnoredRevisionLines > 0 || r.Diagnostics.ExcludedCommitLines > 0 || len(r.Diagnostics.Warnings) > 0 {
		fmt.Fprintln(w)
		if r.Diagnostics.IgnoredRevisionLines > 0 {
			fmt.Fprintf(w, "Note: %d lines still attributed to ignored revisions (e.g. root/new lines)\n",
				r.Diagnostics.IgnoredRevisionLines)
		}
		if r.Diagnostics.ExcludedCommitLines > 0 {
			fmt.Fprintf(w, "Note: %d lines attributed to excluded commits (not counted as self-developed)\n",
				r.Diagnostics.ExcludedCommitLines)
		}
		if len(r.Diagnostics.Warnings) > 0 {
			fmt.Fprintf(w, "Warnings: %d (use --verbose to inspect)\n", len(r.Diagnostics.Warnings))
		}
	}
	return nil
}

// WriteJSON writes the report as indented JSON.
func WriteJSON(w io.Writer, r *Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func pct(num, den int) float64 {
	if den <= 0 {
		return 0
	}
	return float64(num) * 100.0 / float64(den)
}

func truncStr(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return string(r[:maxLen])
	}
	return string(r[:maxLen-3]) + "..."
}
