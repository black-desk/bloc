// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

// Package config holds bloc's Cobra/Viper command line and YAML configuration.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// Version is the bloc version (overridden at build time via -ldflags).
var Version = "dev"

// Config is the fully merged configuration.
type Config struct {
	Repo   string `mapstructure:"repo"`
	Ref    string `mapstructure:"ref"`
	GitBin string `mapstructure:"git"`

	Authors      []string `mapstructure:"author"`
	AuthorsFiles []string `mapstructure:"authors-file"`

	IgnoreRevsFiles     []string `mapstructure:"ignore-revs-file"`
	IgnoreRevs          []string `mapstructure:"ignore-rev"`
	NoAutoIgnoreRevs    bool     `mapstructure:"no-auto-ignore-revs"`
	ExcludeCommits      []string `mapstructure:"exclude-commit"`
	ExcludeCommitsFiles []string `mapstructure:"exclude-commits-file"`

	Include      []string `mapstructure:"include"`
	Exclude      []string `mapstructure:"exclude"`
	IncludeFrom  []string `mapstructure:"include-from"`
	ExcludeFrom  []string `mapstructure:"exclude-from"`
	FilesFrom    []string `mapstructure:"files-from"`
	IncludeLangs []string `mapstructure:"include-lang"`
	ExcludeLangs []string `mapstructure:"exclude-lang"`

	ByFile   bool   `mapstructure:"by-file"`
	ByAuthor bool   `mapstructure:"by-author"`
	JSON     bool   `mapstructure:"json"`
	Output   string `mapstructure:"output"`
	Jobs     int    `mapstructure:"jobs"`

	ConfigPath  string `mapstructure:"config"`
	NoConfig    bool   `mapstructure:"no-config"`
	Verbose     bool   `mapstructure:"verbose"`
	NoProgress  bool   `mapstructure:"no-progress"`
	NoPrefilter bool   `mapstructure:"no-prefilter"`
}

// BindFlags registers all CLI flags on cmd. Every flag is automatically
// available in YAML config files via Viper.
func BindFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.String("repo", ".", "git repository path (default: current directory)")
	f.String("ref", "HEAD", "git revision to analyze")
	f.StringSlice("author", nil, "author email pattern that counts as self-developed, supports * and ? wildcards (e.g. me@corp.com, *@corp.com, @corp.com; repeatable, comma separated)")
	f.StringArray("authors-file", nil, "file with one author email pattern per line (repeatable)")
	f.StringArray("ignore-revs-file", nil, "git blame ignore-revs file (repeatable)")
	f.StringArray("ignore-rev", nil, "revision to ignore in blame (repeatable)")
	f.Bool("no-auto-ignore-revs", false, "do not auto-load .git-blame-ignore-revs")
	f.StringArray("exclude-commit", nil, "commit whose lines are never self-developed (repeatable)")
	f.StringArray("exclude-commits-file", nil, "file with one excluded commit per line (repeatable)")
	f.StringArray("include", nil, "include only files matching this glob (repeatable)")
	f.StringArray("exclude", nil, "exclude files matching this glob (repeatable)")
	f.StringArray("include-from", nil, "file with include globs, one per line (repeatable)")
	f.StringArray("exclude-from", nil, "file with exclude globs, one per line (repeatable)")
	f.StringArray("files-from", nil, "file with exact paths to analyze, one per line (repeatable)")
	f.StringSlice("include-lang", nil, "only analyze these languages (repeatable, comma separated)")
	f.StringSlice("exclude-lang", nil, "skip these languages (repeatable, comma separated)")
	f.Bool("by-file", false, "report per-file results")
	f.Bool("by-author", false, "report per-author breakdown for matched authors")
	f.Bool("json", false, "output JSON")
	f.String("output", "-", "write the report to this file instead of stdout")
	f.Int("jobs", 0, "number of parallel git blame workers (default: min(NumCPU, 8))")
	f.String("git", "git", "path to the git executable")
	f.String("config", "", "explicit config file path")
	f.Bool("no-config", false, "do not read any config file (repo or XDG)")
	f.Bool("verbose", false, "print more diagnostics")
	f.Bool("no-progress", false, "disable terminal progress bar")
	f.Bool("no-prefilter", false, "disable git log author prefiltering (blame all files)")
}

// Load binds flags to Viper, optionally loads the highest-priority config file
// (repo or XDG), and unmarshals the merged Config.
func Load(flags *pflag.FlagSet, repoRoot string) (*Config, error) {
	v := viper.New()
	if err := v.BindPFlags(flags); err != nil {
		return nil, err
	}

	cfgPath, err := FindConfigFile(repoRoot, v.GetString("config"), v.GetBool("no-config"))
	if err != nil {
		return nil, err
	}
	if cfgPath != "" {
		v.SetConfigFile(cfgPath)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("parse %s: %w", cfgPath, err)
		}
		// Map common snake_case / plural YAML keys to their canonical flag names
		// unless the CLI flag was explicitly set.
		aliases := map[string]string{
			"authors":               "author",
			"authors_file":          "authors-file",
			"authors_files":         "authors-file",
			"ignore_revs_file":      "ignore-revs-file",
			"ignore_revs_files":     "ignore-revs-file",
			"ignore_revs":           "ignore-rev",
			"no_auto_ignore_revs":   "no-auto-ignore-revs",
			"exclude_commits":       "exclude-commit",
			"exclude_commits_file":  "exclude-commits-file",
			"exclude_commits_files": "exclude-commits-file",
			"include_from":          "include-from",
			"exclude_from":          "exclude-from",
			"files_from":            "files-from",
			"include_langs":         "include-lang",
			"exclude_langs":         "exclude-lang",
			"by_file":               "by-file",
			"by_author":             "by-author",
			"no_progress":           "no-progress",
			"no_prefilter":          "no-prefilter",
		}
		for alias, target := range aliases {
			if !v.IsSet(alias) {
				continue
			}
			if f := flags.Lookup(target); f != nil && f.Changed {
				continue
			}
			v.Set(target, v.Get(alias))
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	// Use GetStringSlice for slice fields so both YAML scalar strings and lists
	// (e.g. `authors_file: authors.txt` or `authors_file: [a.txt]`) work cleanly.
	cfg.Authors = v.GetStringSlice("author")
	cfg.AuthorsFiles = v.GetStringSlice("authors-file")
	cfg.IgnoreRevsFiles = v.GetStringSlice("ignore-revs-file")
	cfg.IgnoreRevs = v.GetStringSlice("ignore-rev")
	cfg.ExcludeCommits = v.GetStringSlice("exclude-commit")
	cfg.ExcludeCommitsFiles = v.GetStringSlice("exclude-commits-file")
	cfg.Include = v.GetStringSlice("include")
	cfg.Exclude = v.GetStringSlice("exclude")
	cfg.IncludeFrom = v.GetStringSlice("include-from")
	cfg.ExcludeFrom = v.GetStringSlice("exclude-from")
	cfg.FilesFrom = v.GetStringSlice("files-from")
	cfg.IncludeLangs = v.GetStringSlice("include-lang")
	cfg.ExcludeLangs = v.GetStringSlice("exclude-lang")

	// Resolve relative paths coming from the config file against the config
	// file's directory (CLI flags remain relative to CWD).
	if cfgPath != "" {
		cfgDir := filepath.Dir(cfgPath)
		resolveIfFromConfig := func(flagName string, xs []string) {
			if f := flags.Lookup(flagName); f != nil && f.Changed {
				return
			}
			for i, p := range xs {
				if p != "" && !filepath.IsAbs(p) {
					xs[i] = filepath.Join(cfgDir, p)
				}
			}
		}
		resolveIfFromConfig("authors-file", cfg.AuthorsFiles)
		resolveIfFromConfig("ignore-revs-file", cfg.IgnoreRevsFiles)
		resolveIfFromConfig("exclude-commits-file", cfg.ExcludeCommitsFiles)
		resolveIfFromConfig("include-from", cfg.IncludeFrom)
		resolveIfFromConfig("exclude-from", cfg.ExcludeFrom)
		resolveIfFromConfig("files-from", cfg.FilesFrom)
	}

	return &cfg, nil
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
