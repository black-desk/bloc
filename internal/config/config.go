// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

// Package config holds bloc's command line and YAML configuration.
package config

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Version is the bloc version (overridden at build time via -ldflags).
var Version = "dev"

// Config is the fully merged configuration.
type Config struct {
	Repo   string
	Ref    string
	GitBin string

	Authors      []string
	AuthorsFiles []string

	IgnoreRevsFiles     []string
	IgnoreRevs          []string
	NoAutoIgnoreRevs    bool
	ExcludeCommits      []string
	ExcludeCommitsFiles []string

	Include      []string
	Exclude      []string
	IncludeFrom  []string
	ExcludeFrom  []string
	FilesFrom    []string
	IncludeLangs []string
	ExcludeLangs []string

	ByFile   bool
	ByAuthor bool
	JSON     bool
	Output   string
	Jobs     int

	ConfigPath  string
	NoConfig    bool
	Verbose     bool
	NoProgress  bool
	NoPrefilter bool
	Version     bool

	// BaseDir is the directory relative paths in list files are resolved
	// against. It is set by main after the repository root is known.
	BaseDir string

	set map[string]bool
}

// FileConfig is the subset of Config that can be set in .bloc.yaml.
type FileConfig struct {
	Ref                 string   `yaml:"ref"`
	Authors             []string `yaml:"authors"`
	AuthorsFiles        []string `yaml:"authors_files"`
	AuthorsFile         string   `yaml:"authors_file"`
	IgnoreRevsFiles     []string `yaml:"ignore_revs_files"`
	IgnoreRevsFile      string   `yaml:"ignore_revs_file"`
	IgnoreRevs          []string `yaml:"ignore_revs"`
	NoAutoIgnoreRevs    bool     `yaml:"no_auto_ignore_revs"`
	ExcludeCommits      []string `yaml:"exclude_commits"`
	ExcludeCommitsFiles []string `yaml:"exclude_commits_files"`
	ExcludeCommitsFile  string   `yaml:"exclude_commits_file"`
	Include             []string `yaml:"include"`
	Exclude             []string `yaml:"exclude"`
	IncludeFrom         []string `yaml:"include_from"`
	ExcludeFrom         []string `yaml:"exclude_from"`
	FilesFrom           []string `yaml:"files_from"`
	IncludeLangs        []string `yaml:"include_langs"`
	ExcludeLangs        []string `yaml:"exclude_langs"`
	ByFile              bool     `yaml:"by_file"`
	ByAuthor            bool     `yaml:"by_author"`
	JSON                bool     `yaml:"json"`
	Output              string   `yaml:"output"`
	Jobs                int      `yaml:"jobs"`
	Git                 string   `yaml:"git"`
	NoPrefilter         bool     `yaml:"no_prefilter"`
	NoProgress          bool     `yaml:"no_progress"`
}

type stringSlice []string

func (s *stringSlice) String() string { return strings.Join(*s, ",") }

func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}

type commaSlice []string

func (s *commaSlice) String() string { return strings.Join(*s, ",") }

func (s *commaSlice) Set(v string) error {
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			*s = append(*s, p)
		}
	}
	return nil
}

// Parse parses command line arguments. The returned bool is true when the
// caller should exit successfully (help/version).
func Parse(args []string, stdout, stderr io.Writer) (*Config, bool, error) {
	cfg := &Config{
		Repo:   ".",
		Ref:    "HEAD",
		GitBin: "git",
		Jobs:   0,
		Output: "-",
		set:    map[string]bool{},
	}

	fs := flag.NewFlagSet("bloc", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { usage(stderr, fs) }

	var authors commaSlice
	var authorsFiles stringSlice
	var ignoreRevsFiles stringSlice
	var ignoreRevs stringSlice
	var excludeCommits stringSlice
	var excludeCommitsFiles stringSlice
	var include stringSlice
	var exclude stringSlice
	var includeFrom stringSlice
	var excludeFrom stringSlice
	var filesFrom stringSlice
	var includeLangs commaSlice
	var excludeLangs commaSlice

	fs.StringVar(&cfg.Repo, "repo", ".", "git repository path (default: current directory)")
	fs.StringVar(&cfg.Ref, "ref", "HEAD", "git revision to analyze")
	fs.Var(&authors, "author", "author email pattern that counts as self-developed, supports * and ? wildcards (e.g. me@corp.com, *@corp.com, @corp.com; repeatable, comma separated)")
	fs.Var(&authorsFiles, "authors-file", "file with one author email pattern per line (repeatable)")
	fs.Var(&ignoreRevsFiles, "ignore-revs-file", "git blame ignore-revs file (repeatable)")
	fs.Var(&ignoreRevs, "ignore-rev", "revision to ignore in blame (repeatable)")
	fs.BoolVar(&cfg.NoAutoIgnoreRevs, "no-auto-ignore-revs", false, "do not auto-load .git-blame-ignore-revs")
	fs.Var(&excludeCommits, "exclude-commit", "commit whose lines are never self-developed (repeatable)")
	fs.Var(&excludeCommitsFiles, "exclude-commits-file", "file with one excluded commit per line (repeatable)")
	fs.Var(&include, "include", "include only files matching this glob (repeatable)")
	fs.Var(&exclude, "exclude", "exclude files matching this glob (repeatable)")
	fs.Var(&includeFrom, "include-from", "file with include globs, one per line (repeatable)")
	fs.Var(&excludeFrom, "exclude-from", "file with exclude globs, one per line (repeatable)")
	fs.Var(&filesFrom, "files-from", "file with exact paths to analyze, one per line (repeatable)")
	fs.Var(&includeLangs, "include-lang", "only analyze these languages (repeatable, comma separated)")
	fs.Var(&excludeLangs, "exclude-lang", "skip these languages (repeatable, comma separated)")
	fs.BoolVar(&cfg.ByFile, "by-file", false, "report per-file results")
	fs.BoolVar(&cfg.ByAuthor, "by-author", false, "report per-author breakdown for matched authors")
	fs.BoolVar(&cfg.JSON, "json", false, "output JSON")
	fs.StringVar(&cfg.Output, "output", "-", "write the report to this file instead of stdout")
	fs.IntVar(&cfg.Jobs, "jobs", 0, "number of parallel git blame workers (default: min(NumCPU, 8))")
	fs.StringVar(&cfg.GitBin, "git", "git", "path to the git executable")
	fs.StringVar(&cfg.ConfigPath, "config", "", "explicit config file path")
	fs.BoolVar(&cfg.NoConfig, "no-config", false, "do not read any config file (repo or XDG)")
	fs.BoolVar(&cfg.Verbose, "verbose", false, "print more diagnostics")
	fs.BoolVar(&cfg.NoProgress, "no-progress", false, "disable terminal progress bar")
	fs.BoolVar(&cfg.NoPrefilter, "no-prefilter", false, "disable git log author prefiltering (blame all files)")
	fs.BoolVar(&cfg.Version, "version", false, "print version and exit")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil, true, nil
		}
		return nil, false, err
	}
	if fs.NArg() > 0 {
		return nil, false, fmt.Errorf("unexpected positional arguments: %s", strings.Join(fs.Args(), " "))
	}
	if cfg.Version {
		fmt.Fprintf(stdout, "bloc %s\n", Version)
		return nil, true, nil
	}
	cfg.Authors = authors
	cfg.AuthorsFiles = authorsFiles
	cfg.IgnoreRevsFiles = ignoreRevsFiles
	cfg.IgnoreRevs = ignoreRevs
	cfg.ExcludeCommits = excludeCommits
	cfg.ExcludeCommitsFiles = excludeCommitsFiles
	cfg.Include = include
	cfg.Exclude = exclude
	cfg.IncludeFrom = includeFrom
	cfg.ExcludeFrom = excludeFrom
	cfg.FilesFrom = filesFrom
	cfg.IncludeLangs = includeLangs
	cfg.ExcludeLangs = excludeLangs

	fs.Visit(func(f *flag.Flag) { cfg.set[f.Name] = true })
	return cfg, false, nil
}

func usage(w io.Writer, fs *flag.FlagSet) {
	fmt.Fprintf(w, `bloc %s - count self-developed lines of code

Usage:
  bloc [options]

bloc uses scc's language & line-classification engine together with git blame
to determine, per line, whether the author's email domain belongs to one of
the target domains.

Examples:
  bloc --author '*@corp.com'
  bloc --author me@black-desk.cn --author '*@corp.com.cn' --ignore-revs-file .git-blame-ignore-revs
  bloc --author '@corp.com' --exclude-commits-file vendor-commits.txt --by-file --json

Options:
`, Version)
	fs.PrintDefaults()
}

// FindConfigFile returns the single highest-priority config file to use, or ""
// when none exists (or noConfig is true). Search order (highest to lowest):
//  1. explicit --config path
//  2. <repoRoot>/.bloc.yaml, <repoRoot>/.bloc.yml
//  3. $XDG_CONFIG_HOME/bloc/config.yaml, config.yml (default ~/.config)
//  4. each dir in $XDG_CONFIG_DIRS/bloc/config.yaml, config.yml (default /etc/xdg)
func FindConfigFile(repoRoot, explicit string, noConfig bool) (string, error) {
	if noConfig {
		return "", nil
	}
	if explicit != "" {
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("config file: %w", err)
		}
		return explicit, nil
	}

	var candidates []string
	for _, name := range []string{".bloc.yaml", ".bloc.yml"} {
		candidates = append(candidates, filepath.Join(repoRoot, name))
	}

	xdgHome := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if xdgHome == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			xdgHome = filepath.Join(home, ".config")
		}
	}
	if xdgHome != "" {
		for _, name := range []string{"config.yaml", "config.yml"} {
			candidates = append(candidates, filepath.Join(xdgHome, "bloc", name))
		}
	}

	xdgDirs := strings.TrimSpace(os.Getenv("XDG_CONFIG_DIRS"))
	if xdgDirs == "" {
		xdgDirs = "/etc/xdg"
	}
	for _, dir := range filepath.SplitList(xdgDirs) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		for _, name := range []string{"config.yaml", "config.yml"} {
			candidates = append(candidates, filepath.Join(dir, "bloc", name))
		}
	}

	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", nil
}

// LoadFile reads a YAML config file.
func LoadFile(path string) (*FileConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var fc FileConfig
	if err := yaml.Unmarshal(data, &fc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if fc.AuthorsFile != "" {
		fc.AuthorsFiles = append(fc.AuthorsFiles, fc.AuthorsFile)
	}
	if fc.IgnoreRevsFile != "" {
		fc.IgnoreRevsFiles = append(fc.IgnoreRevsFiles, fc.IgnoreRevsFile)
	}
	if fc.ExcludeCommitsFile != "" {
		fc.ExcludeCommitsFiles = append(fc.ExcludeCommitsFiles, fc.ExcludeCommitsFile)
	}

	cfgDir := filepath.Dir(path)
	resolveSlice := func(xs []string) {
		for i, p := range xs {
			if p != "" && !filepath.IsAbs(p) {
				xs[i] = filepath.Join(cfgDir, p)
			}
		}
	}
	resolveSlice(fc.AuthorsFiles)
	resolveSlice(fc.IgnoreRevsFiles)
	resolveSlice(fc.ExcludeCommitsFiles)
	resolveSlice(fc.IncludeFrom)
	resolveSlice(fc.ExcludeFrom)
	resolveSlice(fc.FilesFrom)

	return &fc, nil
}

// Merge overlays CLI values (cfg) on top of file values (fc). CLI scalar flags
// win; list values are appended (union).
func Merge(cfg *Config, fc *FileConfig) {
	if fc == nil {
		return
	}
	if !cfg.set["ref"] && fc.Ref != "" {
		cfg.Ref = fc.Ref
	}
	if !cfg.set["no-auto-ignore-revs"] {
		cfg.NoAutoIgnoreRevs = fc.NoAutoIgnoreRevs
	}
	if !cfg.set["by-file"] {
		cfg.ByFile = fc.ByFile
	}
	if !cfg.set["by-author"] {
		cfg.ByAuthor = fc.ByAuthor
	}
	if !cfg.set["json"] {
		cfg.JSON = fc.JSON
	}
	if !cfg.set["jobs"] && fc.Jobs > 0 {
		cfg.Jobs = fc.Jobs
	}
	if !cfg.set["git"] && fc.Git != "" {
		cfg.GitBin = fc.Git
	}
	if !cfg.set["output"] && fc.Output != "" {
		cfg.Output = fc.Output
	}
	if !cfg.set["no-prefilter"] {
		cfg.NoPrefilter = fc.NoPrefilter
	}
	if !cfg.set["no-progress"] {
		cfg.NoProgress = fc.NoProgress
	}

	cfg.Authors = append(cfg.Authors, fc.Authors...)
	cfg.AuthorsFiles = append(cfg.AuthorsFiles, fc.AuthorsFiles...)
	cfg.IgnoreRevsFiles = append(cfg.IgnoreRevsFiles, fc.IgnoreRevsFiles...)
	cfg.IgnoreRevs = append(cfg.IgnoreRevs, fc.IgnoreRevs...)
	cfg.ExcludeCommits = append(cfg.ExcludeCommits, fc.ExcludeCommits...)
	cfg.ExcludeCommitsFiles = append(cfg.ExcludeCommitsFiles, fc.ExcludeCommitsFiles...)
	cfg.Include = append(cfg.Include, fc.Include...)
	cfg.Exclude = append(cfg.Exclude, fc.Exclude...)
	cfg.IncludeFrom = append(cfg.IncludeFrom, fc.IncludeFrom...)
	cfg.ExcludeFrom = append(cfg.ExcludeFrom, fc.ExcludeFrom...)
	cfg.FilesFrom = append(cfg.FilesFrom, fc.FilesFrom...)
	cfg.IncludeLangs = append(cfg.IncludeLangs, fc.IncludeLangs...)
	cfg.ExcludeLangs = append(cfg.ExcludeLangs, fc.ExcludeLangs...)
}

// ReadListFile reads a newline separated list. '#' starts a comment and blank
// lines are ignored. Paths starting with '#' can be written as './#name'.
func ReadListFile(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.Index(line, " #"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out, nil
}
