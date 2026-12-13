package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMergeYAMLAndCLI(t *testing.T) {
	dir := t.TempDir()
	yml := `
ref: main
authors:
  - '*@corp.com'
authors_file: authors.txt
ignore_revs_file: .git-blame-ignore-revs
exclude_commits_file: excluded.txt
`
	p := filepath.Join(dir, ".bloc.yaml")
	if err := os.WriteFile(p, []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}

	fc, err := LoadFile(p)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}

	var out, errBuf bytes.Buffer
	cfg, exitOK, err := Parse([]string{"--ref", "dev", "--author", "me@corp.com.cn"}, &out, &errBuf)
	if err != nil || exitOK {
		t.Fatalf("Parse: exitOK=%v err=%v", exitOK, err)
	}
	Merge(cfg, fc)

	if cfg.Ref != "dev" {
		t.Errorf("CLI --ref should win, got %q", cfg.Ref)
	}
	if len(cfg.Authors) != 2 {
		t.Errorf("expected 2 merged authors, got %v", cfg.Authors)
	}
	if len(cfg.AuthorsFiles) != 1 || cfg.AuthorsFiles[0] != filepath.Join(dir, "authors.txt") {
		t.Errorf("unexpected AuthorsFiles: %v", cfg.AuthorsFiles)
	}
	if len(cfg.IgnoreRevsFiles) != 1 || cfg.IgnoreRevsFiles[0] != filepath.Join(dir, ".git-blame-ignore-revs") {
		t.Errorf("unexpected IgnoreRevsFiles: %v", cfg.IgnoreRevsFiles)
	}
	if len(cfg.ExcludeCommitsFiles) != 1 || cfg.ExcludeCommitsFiles[0] != filepath.Join(dir, "excluded.txt") {
		t.Errorf("unexpected ExcludeCommitsFiles: %v", cfg.ExcludeCommitsFiles)
	}
}

func TestFindConfigFileXDGPriority(t *testing.T) {
	repoDir := t.TempDir()
	xdgHome := t.TempDir()
	xdgDir1 := t.TempDir()
	xdgDir2 := t.TempDir()

	t.Setenv("XDG_CONFIG_HOME", xdgHome)
	t.Setenv("XDG_CONFIG_DIRS", xdgDir1+string(os.PathListSeparator)+xdgDir2)

	write := func(p string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("authors: ['@a.com']\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Only xdgDir2 exists -> picked
	pDir2 := filepath.Join(xdgDir2, "bloc", "config.yaml")
	write(pDir2)
	got, err := FindConfigFile(repoDir, "", false)
	if err != nil || got != pDir2 {
		t.Fatalf("step1: got %q (err=%v), want %q", got, err, pDir2)
	}

	// 2. xdgDir1 overrides xdgDir2
	pDir1 := filepath.Join(xdgDir1, "bloc", "config.yml")
	write(pDir1)
	got, err = FindConfigFile(repoDir, "", false)
	if err != nil || got != pDir1 {
		t.Fatalf("step2: got %q (err=%v), want %q", got, err, pDir1)
	}

	// 3. XDG_CONFIG_HOME overrides XDG_CONFIG_DIRS
	pHome := filepath.Join(xdgHome, "bloc", "config.yaml")
	write(pHome)
	got, err = FindConfigFile(repoDir, "", false)
	if err != nil || got != pHome {
		t.Fatalf("step3: got %q (err=%v), want %q", got, err, pHome)
	}

	// 4. Repo .bloc.yaml overrides XDG_CONFIG_HOME
	pRepo := filepath.Join(repoDir, ".bloc.yaml")
	write(pRepo)
	got, err = FindConfigFile(repoDir, "", false)
	if err != nil || got != pRepo {
		t.Fatalf("step4: got %q (err=%v), want %q", got, err, pRepo)
	}

	// 5. --no-config disables all
	got, err = FindConfigFile(repoDir, "", true)
	if err != nil || got != "" {
		t.Fatalf("step5: got %q (err=%v), want empty", got, err)
	}
}
