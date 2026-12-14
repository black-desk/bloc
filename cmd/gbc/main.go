// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/black-desk/gbc/internal/analyzer"
	"github.com/black-desk/gbc/internal/blame"
	"github.com/black-desk/gbc/internal/config"
	"github.com/black-desk/gbc/internal/filter"
	"github.com/black-desk/gbc/internal/gitrepo"
	"github.com/black-desk/gbc/internal/progress"
	"github.com/black-desk/gbc/internal/report"
	"github.com/spf13/cobra"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	exitCode := 0
	cmd := &cobra.Command{
		Use:           "gbc",
		Short:         "Count author-attributed lines of code in a Git repository",
		Version:       config.Version,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			repoPath, _ := cmd.Flags().GetString("repo")
			gitBin, _ := cmd.Flags().GetString("git")
			repo, err := gitrepo.Open(repoPath, gitBin)
			if err != nil {
				exitCode = 1
				return err
			}
			cfg, err := config.Load(cmd.Flags(), repo.Root)
			if err != nil {
				exitCode = 1
				return err
			}
			// Re-open repo if config file overrode repo or git binary.
			if cfg.Repo != repoPath || cfg.GitBin != gitBin {
				repo, err = gitrepo.Open(cfg.Repo, cfg.GitBin)
				if err != nil {
					exitCode = 1
					return err
				}
			}
			code, err := execute(cfg, repo, stdout, stderr)
			exitCode = code
			return err
		},
	}
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	cmd.SetArgs(args)
	config.BindFlags(cmd)

	if err := cmd.Execute(); err != nil {
		if exitCode == 0 {
			exitCode = 2
		}
		fmt.Fprintf(stderr, "gbc: %v\n", err)
		return exitCode
	}
	return exitCode
}

func execute(cfg *config.Config, repo *gitrepo.Repo, stdout, stderr io.Writer) (int, error) {

	// Collect author email patterns.
	authors := append([]string(nil), cfg.Authors...)
	for _, af := range cfg.AuthorsFiles {
		items, err := config.ReadListFile(af)
		if err != nil {
			return 1, fmt.Errorf("authors file %s: %w", af, err)
		}
		authors = append(authors, items...)
	}
	if len(authors) == 0 {
		return 2, fmt.Errorf("at least one --author or --authors-file is required")
	}
	matcher := blame.NewEmailMatcher(authors)

	// Resolve target ref.
	commitSHA, err := repo.ResolveRef(cfg.Ref)
	if err != nil {
		return 1, err
	}

	cgStatus := repo.CommitGraphStatus()
	hasCommitGraph := cgStatus == gitrepo.CommitGraphReady
	switch cgStatus {
	case gitrepo.CommitGraphReady:
	case gitrepo.CommitGraphMissing:
		fmt.Fprintf(stderr, "gbc: warning: no git commit-graph found; run `git commit-graph write --reachable --changed-paths` to speed up analysis\n")
	case gitrepo.CommitGraphNoBloom:
		fmt.Fprintf(stderr, "gbc: warning: git commit-graph lacks changed-path Bloom filters; run `git commit-graph write --reachable --changed-paths` to speed up analysis\n")
	case gitrepo.CommitGraphShallow:
		fmt.Fprintf(stderr, "gbc: warning: repository is shallow; git does not support commit-graph in shallow repositories (unshallow the repository before running `git commit-graph write --reachable --changed-paths`)\n")
	case gitrepo.CommitGraphIncompatible:
		fmt.Fprintf(stderr, "gbc: warning: repository uses grafts or replace objects; git disables commit-graph in incompatible repositories\n")
	case gitrepo.CommitGraphDisabled:
		fmt.Fprintf(stderr, "gbc: warning: git commit-graph or changed-path Bloom filters are disabled in git config (check core.commitGraph and commitGraph.readChangedPaths)\n")
	}

	// Build filter.
	include := append([]string(nil), cfg.Include...)
	for _, f := range cfg.IncludeFrom {
		items, err := config.ReadListFile(f)
		if err != nil {
			return 1, fmt.Errorf("include-from %s: %w", f, err)
		}
		include = append(include, items...)
	}
	exclude := append([]string(nil), cfg.Exclude...)
	for _, f := range cfg.ExcludeFrom {
		items, err := config.ReadListFile(f)
		if err != nil {
			return 1, fmt.Errorf("exclude-from %s: %w", f, err)
		}
		exclude = append(exclude, items...)
	}
	var filesFrom []string
	for _, f := range cfg.FilesFrom {
		items, err := config.ReadListFile(f)
		if err != nil {
			return 1, fmt.Errorf("files-from %s: %w", f, err)
		}
		filesFrom = append(filesFrom, items...)
	}
	flt, err := filter.New(filter.Options{
		Include:      include,
		Exclude:      exclude,
		FilesFrom:    filesFrom,
		IncludeLangs: cfg.IncludeLangs,
		ExcludeLangs: cfg.ExcludeLangs,
	})
	if err != nil {
		return 1, err
	}

	// Collect and resolve ignore-revs.
	ignoreFiles := append([]string(nil), cfg.IgnoreRevsFiles...)
	if !cfg.NoAutoIgnoreRevs {
		if !repo.Bare {
			autoFile := filepath.Join(repo.Root, ".git-blame-ignore-revs")
			if _, err := os.Stat(autoFile); err == nil {
				ignoreFiles = append(ignoreFiles, autoFile)
			}
		}
		if gitCfgIgnore := repo.ConfigGet("blame.ignoreRevsFile"); gitCfgIgnore != "" {
			p := gitCfgIgnore
			if !filepath.IsAbs(p) {
				p = filepath.Join(repo.Root, p)
			}
			if _, err := os.Stat(p); err == nil {
				ignoreFiles = append(ignoreFiles, p)
			}
		}
	}
	ignoreSet, err := resolveRevSet(repo, ignoreFiles, cfg.IgnoreRevs)
	if err != nil {
		return 1, fmt.Errorf("ignore-revs: %w", err)
	}

	// Collect and resolve excluded commits.
	excludeSet, err := resolveRevSet(repo, cfg.ExcludeCommitsFiles, cfg.ExcludeCommits)
	if err != nil {
		return 1, fmt.Errorf("exclude-commits: %w", err)
	}

	// List and filter tree entries.
	allEntries, err := repo.LsTree(commitSHA)
	if err != nil {
		return 1, err
	}

	var warnings []string
	selected := make([]gitrepo.TreeEntry, 0, len(allEntries))
	allHeadPaths := make(map[string]struct{}, len(allEntries))
	for _, e := range allEntries {
		if e.Type != "blob" || (e.Mode != "100644" && e.Mode != "100755") {
			continue
		}
		allHeadPaths[e.Path] = struct{}{}
		if !flt.MatchPath(e.Path) {
			continue
		}
		selected = append(selected, e)
	}

	// Write merged ignore-revs temp file if needed.
	var ignoreRevsTmp string
	if len(ignoreSet) > 0 {
		f, err := os.CreateTemp("", "gbc-ignore-revs-*")
		if err != nil {
			return 1, fmt.Errorf("create ignore-revs temp file: %w", err)
		}
		ignoreRevsTmp = f.Name()
		defer os.Remove(ignoreRevsTmp)
		shas := make([]string, 0, len(ignoreSet))
		for sha := range ignoreSet {
			shas = append(shas, sha)
		}
		sort.Strings(shas)
		_, werr := f.WriteString(strings.Join(shas, "\n") + "\n")
		cerr := f.Close()
		if werr != nil || cerr != nil {
			return 1, fmt.Errorf("write ignore-revs: %w", werr)
		}
	}

	// Stream blobs in memory and classify per line with scc.
	showProgress := !cfg.NoProgress && progress.IsTTY(stderr)
	countBar := progress.New(stderr, "counting", len(selected), showProgress)
	var targets []*analyzer.FileAnalysis
	err = repo.ReadBlobs(selected, func(e gitrepo.TreeEntry, content []byte) error {
		countBar.Inc()
		fa, ok := analyzer.Analyze(e.Path, content)
		if !ok {
			return nil
		}
		if !flt.MatchLang(fa.Language) {
			return nil
		}
		targets = append(targets, fa)
		return nil
	})
	countBar.Finish()
	if err != nil {
		return 1, err
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Path < targets[j].Path })

	jobs := cfg.Jobs
	if jobs <= 0 {
		jobs = runtime.NumCPU()
		if jobs > 8 {
			jobs = 8
		}
		if jobs < 1 {
			jobs = 1
		}
	}

	// Optionally prefilter files to blame using git log --author.
	var blameCandidates map[string]struct{}
	if !cfg.NoPrefilter && len(targets) > 0 {
		logSpin := progress.NewSpinner(stderr, "filtering", "commits", showProgress)
		var renameBar *progress.Bar
		var renameSpin *progress.Spinner
		hooks := &gitrepo.PrefilterHooks{
			OnCommit:  func() { logSpin.Inc() },
			OnLogDone: func() { logSpin.Finish() },
			OnRenameStart: func(total int) {
				if total > 0 {
					renameBar = progress.New(stderr, "renames ", total, showProgress)
				} else {
					renameSpin = progress.NewSpinner(stderr, "renames  ", "renames", showProgress)
				}
			},
			OnRenameStep: func() {
				if renameBar != nil {
					renameBar.Inc()
				} else if renameSpin != nil {
					renameSpin.Inc()
				}
			},
			OnRenameDone: func() {
				if renameBar != nil {
					renameBar.Finish()
				}
				if renameSpin != nil {
					renameSpin.Finish()
				}
			},
		}
		cands, err := repo.PrefilterCandidatePaths(commitSHA, authors, excludeSet, allHeadPaths, jobs, hasCommitGraph, hooks)
		logSpin.Finish()
		if renameBar != nil {
			renameBar.Finish()
		}
		if renameSpin != nil {
			renameSpin.Finish()
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("prefilter failed (falling back to full blame): %v", err))
		} else {
			blameCandidates = cands
		}
	}

	// Parallel git blame.
	fileRows := make([]report.FileRow, len(targets))
	var mu sync.Mutex
	var ignoredRevLines, excludedCommitLines int
	authorMap := make(map[string]*report.AuthorRow)

	type workItem struct {
		idx int
		fa  *analyzer.FileAnalysis
	}
	var toBlame []workItem
	for i, fa := range targets {
		row := report.FileRow{
			Path:     fa.Path,
			Language: fa.Language,
			Blank:    fa.Blank,
			Comment:  fa.Comment,
			Code:     fa.Code,
		}
		fileRows[i] = row
		if blameCandidates != nil {
			if _, ok := blameCandidates[fa.Path]; !ok {
				continue
			}
		}
		toBlame = append(toBlame, workItem{idx: i, fa: fa})
	}

	workCh := make(chan workItem, len(toBlame))
	for _, item := range toBlame {
		workCh <- item
	}
	close(workCh)

	var wg sync.WaitGroup
	blameBar := progress.New(stderr, "blaming ", len(toBlame), showProgress)
	for w := 0; w < jobs; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range workCh {
				deferFunc := func() { blameBar.Inc() }
				fa := item.fa
				row := fileRows[item.idx]

				raw, err := repo.Blame(commitSHA, fa.Path, ignoreRevsTmp)
				if err != nil {
					mu.Lock()
					warnings = append(warnings, err.Error())
					mu.Unlock()
					fileRows[item.idx] = row
					deferFunc()
					continue
				}
				attrs, err := blame.ParsePorcelain(raw)
				if err != nil {
					mu.Lock()
					warnings = append(warnings, fmt.Sprintf("%s: parse blame: %v", fa.Path, err))
					mu.Unlock()
					fileRows[item.idx] = row
					deferFunc()
					continue
				}
				if len(attrs) != len(fa.Lines) {
					mu.Lock()
					warnings = append(warnings, fmt.Sprintf("%s: blame lines (%d) != classified lines (%d)", fa.Path, len(attrs), len(fa.Lines)))
					mu.Unlock()
					fileRows[item.idx] = row
					deferFunc()
					continue
				}

				localIgnored := 0
				localExcluded := 0
				var localAuthors map[string]*report.AuthorRow
				if cfg.ByAuthor {
					localAuthors = make(map[string]*report.AuthorRow)
				}
				for i, attr := range attrs {
					_, isIgnored := ignoreSet[attr.Commit]
					if isIgnored {
						localIgnored++
					}
					_, isExcluded := excludeSet[attr.Commit]
					if isExcluded {
						localExcluded++
					}

					isSelf := !isExcluded && matcher.MatchEmail(attr.Email)
					if isSelf {
						var ar *report.AuthorRow
						if cfg.ByAuthor {
							ar = localAuthors[attr.Email]
							if ar == nil {
								ar = &report.AuthorRow{Author: attr.Email, Files: 1}
								localAuthors[attr.Email] = ar
							}
						}
						switch fa.Lines[i] {
						case analyzer.Blank:
							row.SelfBlank++
							if ar != nil {
								ar.Blank++
							}
						case analyzer.Comment:
							row.SelfComment++
							if ar != nil {
								ar.Comment++
							}
						case analyzer.Code:
							row.SelfCode++
							if ar != nil {
								ar.Code++
							}
						}
					}
				}

				if localIgnored > 0 || localExcluded > 0 || len(localAuthors) > 0 {
					mu.Lock()
					ignoredRevLines += localIgnored
					excludedCommitLines += localExcluded
					for email, la := range localAuthors {
						ga := authorMap[email]
						if ga == nil {
							ga = &report.AuthorRow{Author: email}
							authorMap[email] = ga
						}
						ga.Files += la.Files
						ga.Blank += la.Blank
						ga.Comment += la.Comment
						ga.Code += la.Code
					}
					mu.Unlock()
				}
				fileRows[item.idx] = row
				deferFunc()
			}
		}()
	}
	wg.Wait()
	blameBar.Finish()

	hdr := report.Header{
		Repo:                 repo.Root,
		Ref:                  cfg.Ref,
		Commit:               commitSHA,
		Authors:              authors,
		Engine:               "scc",
		IgnoreRevsCount:      len(ignoreSet),
		ExcludedCommitsCount: len(excludeSet),
	}
	diag := report.Diagnostics{
		IgnoredRevisionLines: ignoredRevLines,
		ExcludedCommitLines:  excludedCommitLines,
		Warnings:             warnings,
	}
	var authorRows []report.AuthorRow
	if cfg.ByAuthor {
		authorRows = make([]report.AuthorRow, 0, len(authorMap))
		for _, a := range authorMap {
			authorRows = append(authorRows, *a)
		}
	}
	rep := report.Build(hdr, fileRows, authorRows, diag, cfg.ByFile)

	out := stdout
	if cfg.Output != "" && cfg.Output != "-" {
		f, err := os.Create(cfg.Output)
		if err != nil {
			return 1, fmt.Errorf("create output %s: %w", cfg.Output, err)
		}
		defer f.Close()
		out = f
	}

	if cfg.JSON {
		err = report.WriteJSON(out, rep)
	} else {
		err = report.WriteText(out, rep, cfg.ByFile)
	}
	if err != nil {
		return 1, fmt.Errorf("write report: %w", err)
	}

	if cfg.Verbose && len(warnings) > 0 {
		for _, w := range warnings {
			fmt.Fprintf(stderr, "warning: %s\n", w)
		}
	}
	return 0, nil
}

func resolveRevSet(repo *gitrepo.Repo, files []string, direct []string) (map[string]struct{}, error) {
	raw := append([]string(nil), direct...)
	for _, f := range files {
		items, err := config.ReadListFile(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		raw = append(raw, items...)
	}
	set := make(map[string]struct{}, len(raw))
	for _, rev := range raw {
		sha, err := repo.ResolveRef(rev)
		if err != nil {
			return nil, err
		}
		set[sha] = struct{}{}
	}
	return set, nil
}
