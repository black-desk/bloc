// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

package e2e

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/black-desk/gbc/internal/report"
)

var gbcBin string

func TestMain(m *testing.M) {
	gbcBin = os.Getenv("GBC_BIN")
	if gbcBin == "" {
		tmpDir, err := os.MkdirTemp("", "gbc-e2e-bin-*")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(tmpDir)
		gbcBin = filepath.Join(tmpDir, "gbc")
		cmd := exec.Command("go", "build", "-o", gbcBin, "github.com/black-desk/gbc/cmd/gbc")
		if out, err := cmd.CombinedOutput(); err != nil {
			panic("build gbc for e2e: " + err.Error() + "\n" + string(out))
		}
	}
	os.Exit(m.Run())
}

func runGbc(t *testing.T, env []string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(gbcBin, args...)
	cmd.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("exec gbc failed: %v", err)
		}
	}
	return stdout.String(), stderr.String(), code
}

func gitRun(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, dir, rel string, content []byte) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, dir, name, email, msg string) string {
	t.Helper()
	gitRun(t, dir, nil, "add", "-A")
	env := []string{
		"GIT_AUTHOR_NAME=" + name,
		"GIT_AUTHOR_EMAIL=" + email,
		"GIT_COMMITTER_NAME=" + name,
		"GIT_COMMITTER_EMAIL=" + email,
	}
	gitRun(t, dir, env, "commit", "-m", msg)
	return gitRun(t, dir, nil, "rev-parse", "HEAD")
}

func TestE2EBlameIgnoreExcludeAndByAuthor(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, nil, "init")

	// Commit 1: Alice creates C file with block comment and string containing "/*"
	writeFile(t, repo, "src/app.c", []byte(strings.Join([]string{
		"// header comment",
		"",
		"int add(int a, int b) {",
		"    char *s = \"/*\";",
		"    return a + b;",
		"}",
		"",
	}, "\n")))
	// Binary file should be skipped automatically
	writeFile(t, repo, "src/bin.c", []byte{'i', 'n', 't', 0, 'x', '\n'})
	_ = commitAll(t, repo, "Alice", "alice@corp.com", "initial")

	// Commit 2: Bob edits return line
	writeFile(t, repo, "src/app.c", []byte(strings.Join([]string{
		"// header comment",
		"",
		"int add(int a, int b) {",
		"    char *s = \"/*\";",
		"    return a + b + 1;",
		"}",
		"",
	}, "\n")))
	_ = commitAll(t, repo, "Bob", "bob@external.org", "bob edit")

	// Commit 3: Alice reformats Bob's line
	writeFile(t, repo, "src/app.c", []byte(strings.Join([]string{
		"// header comment",
		"",
		"int add(int a, int b) {",
		"    char *s = \"/*\";",
		"    return (a + b + 1);",
		"}",
		"",
	}, "\n")))
	fmtSHA := commitAll(t, repo, "Alice", "alice@corp.com", "format")

	// Commit 4: Carol imports vendor code
	writeFile(t, repo, "vendor/lib.c", []byte("// vendor\nint v(void) {\n    return 1;\n}\n"))
	vendorSHA := commitAll(t, repo, "Carol", "carol@corp.com.cn", "import vendor")

	// Commit 5: Dave adds a shell script
	writeFile(t, repo, "scripts/run.sh", []byte("#!/bin/sh\n# note\n\necho hi\n"))
	_ = commitAll(t, repo, "Dave", "dave@eng.corp.com", "add script")

	stdout, stderr, code := runGbc(t, nil,
		"--repo", repo,
		"--no-config",
		"--author", "alice@corp.com,*@corp.com.cn,*@*.corp.com",
		"--ignore-rev", fmtSHA,
		"--exclude-commit", vendorSHA,
		"--by-file",
		"--by-author",
		"--json",
	)
	if code != 0 {
		t.Fatalf("gbc exited %d: %s", code, stderr)
	}

	var rep report.Report
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout)
	}

	byPath := map[string]report.FileRow{}
	for _, f := range rep.Files {
		byPath[f.Path] = f
	}
	if _, exists := byPath["src/bin.c"]; exists {
		t.Error("expected binary file src/bin.c to be skipped")
	}
	app := byPath["src/app.c"]
	if app.Blank != 1 || app.SelfBlank != 1 ||
		app.Comment != 1 || app.SelfComment != 1 ||
		app.Code != 4 || app.SelfCode != 3 {
		t.Errorf("src/app.c = %+v, want blank=1/1 comment=1/1 code=4/3", app)
	}
	ven := byPath["vendor/lib.c"]
	if ven.Code != 3 || ven.SelfCode != 0 || ven.SelfComment != 0 {
		t.Errorf("vendor/lib.c = %+v, want code=3 self=0", ven)
	}
	if len(rep.Authors) != 2 {
		t.Fatalf("expected 2 matched authors, got %+v", rep.Authors)
	}

	// Also verify text output renders cleanly with expected column headers.
	txtOut, txtErr, txtCode := runGbc(t, nil,
		"--repo", repo,
		"--no-config",
		"--author", "alice@corp.com",
		"--by-author",
	)
	if txtCode != 0 {
		t.Fatalf("gbc text exited %d: %s", txtCode, txtErr)
	}
	if !strings.Contains(txtOut, "OCode") || !strings.Contains(txtOut, "Own%") || !strings.Contains(txtOut, "alice@corp.com") {
		t.Errorf("unexpected text output:\n%s", txtOut)
	}
}

func TestE2ERenamePrefilterWithAndWithoutCommitGraph(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, nil, "init")

	writeFile(t, repo, "a.c", []byte("int x = 1;\nint y = 2;\n"))
	_ = commitAll(t, repo, "Alice", "alice@corp.com", "init")

	// Multi-hop rename by external author
	gitRun(t, repo, nil, "mv", "a.c", "b.c")
	_ = commitAll(t, repo, "Bob", "bob@external.org", "rename 1")

	gitRun(t, repo, nil, "mv", "b.c", "c.c")
	_ = commitAll(t, repo, "Bob", "bob@external.org", "rename 2")

	// 1. Without commit-graph: should warn and still find c.c via git log --diff-filter=R
	out1, err1, code1 := runGbc(t, nil, "--repo", repo, "--no-config", "--author", "@corp.com", "--json")
	if code1 != 0 {
		t.Fatalf("run without commit-graph failed: %s", err1)
	}
	if !strings.Contains(err1, "commit-graph") {
		t.Errorf("expected commit-graph warning, got: %q", err1)
	}

	// 2. Write commit-graph with --changed-paths: no warning, uses rev-list -n 1
	gitRun(t, repo, nil, "commit-graph", "write", "--reachable", "--changed-paths")
	out2, err2, code2 := runGbc(t, nil, "--repo", repo, "--no-config", "--author", "@corp.com", "--json")
	if code2 != 0 {
		t.Fatalf("run with commit-graph failed: %s", err2)
	}
	if strings.Contains(err2, "commit-graph") {
		t.Errorf("unexpected commit-graph warning when BIDX graph exists: %q", err2)
	}

	// 3. Compare both against --no-prefilter
	outFull, errFull, codeFull := runGbc(t, nil, "--repo", repo, "--no-config", "--author", "@corp.com", "--no-prefilter", "--json")
	if codeFull != 0 {
		t.Fatalf("run --no-prefilter failed: %s", errFull)
	}

	var r1, r2, rFull report.Report
	_ = json.Unmarshal([]byte(out1), &r1)
	_ = json.Unmarshal([]byte(out2), &r2)
	_ = json.Unmarshal([]byte(outFull), &rFull)
	if r1.Total.SelfCode != 2 || r2.Total != rFull.Total || r1.Total != rFull.Total {
		t.Errorf("mismatch: no-graph=%+v graph=%+v full=%+v", r1.Total, r2.Total, rFull.Total)
	}
}

func TestE2EFiltersAndXDGConfig(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, nil, "init")
	writeFile(t, repo, "src/main.c", []byte("int main(void) { return 0; }\n"))
	writeFile(t, repo, "vendor/dep.c", []byte("int dep(void) { return 0; }\n"))
	writeFile(t, repo, "scripts/a.sh", []byte("echo hi\n"))
	_ = commitAll(t, repo, "Alice", "alice@corp.com", "init")

	xdgHome := t.TempDir()
	xdgDirs := t.TempDir()
	authorsPath := filepath.Join(xdgHome, "gbc", "authors.txt")
	writeFile(t, xdgHome, "gbc/authors.txt", []byte("alice@corp.com\n"))
	writeFile(t, xdgHome, "gbc/config.yaml", []byte("authors_file: "+authorsPath+"\nexclude:\n  - '**/vendor/**'\n"))
	// Lower-priority XDG_CONFIG_DIRS should be ignored when XDG_CONFIG_HOME exists
	writeFile(t, xdgDirs, "gbc/config.yaml", []byte("authors:\n  - 'nobody@nowhere.test'\n"))

	env := []string{
		"XDG_CONFIG_HOME=" + xdgHome,
		"XDG_CONFIG_DIRS=" + xdgDirs,
	}
	stdout, stderr, code := runGbc(t, env, "--repo", repo, "--include-lang", "C", "--by-file", "--json")
	if code != 0 {
		t.Fatalf("gbc failed: %s", stderr)
	}
	var rep report.Report
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(rep.Files) != 1 || rep.Files[0].Path != "src/main.c" || rep.Files[0].SelfCode != 1 {
		t.Errorf("unexpected files: %+v", rep.Files)
	}
}

func TestE2ECobraAndViperParity(t *testing.T) {
	// 1. --version and --help
	verOut, verErr, verCode := runGbc(t, nil, "--version")
	if verCode != 0 || !strings.Contains(verOut, "gbc version") {
		t.Fatalf("--version failed (code=%d): out=%q err=%q", verCode, verOut, verErr)
	}
	helpOut, helpErr, helpCode := runGbc(t, nil, "--help")
	if helpCode != 0 || !strings.Contains(helpOut, "--no-prefilter") || !strings.Contains(helpOut, "--by-author") {
		t.Fatalf("--help failed (code=%d): out=%q err=%q", helpCode, helpOut, helpErr)
	}

	// 2. Every CLI flag works in kebab-case YAML via Viper, and CLI flags override YAML
	repo := t.TempDir()
	gitRun(t, repo, nil, "init")
	writeFile(t, repo, "a.c", []byte("int a = 1;\n"))
	writeFile(t, repo, "b.sh", []byte("echo hi\n"))
	_ = commitAll(t, repo, "Alice", "alice@corp.com", "init")

	writeFile(t, repo, ".gbc.yaml", []byte(strings.Join([]string{
		"author:",
		"  - alice@corp.com",
		"include-lang:",
		"  - C",
		"by-author: true",
		"by-file: true",
		"json: true",
		"no-prefilter: true",
		"",
	}, "\n")))

	stdout, stderr, code := runGbc(t, nil, "--repo", repo)
	if code != 0 {
		t.Fatalf("gbc with .gbc.yaml failed (code=%d): %s", code, stderr)
	}
	var rep report.Report
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("expected JSON output from .gbc.yaml: %v\n%s", err, stdout)
	}
	if len(rep.Files) != 1 || rep.Files[0].Path != "a.c" || len(rep.Authors) != 1 || rep.Authors[0].Author != "alice@corp.com" {
		t.Errorf("unexpected report from kebab-case YAML: files=%+v authors=%+v", rep.Files, rep.Authors)
	}

	// CLI --json=false overrides json: true in .gbc.yaml
	txtOut, txtErr, txtCode := runGbc(t, nil, "--repo", repo, "--json=false")
	if txtCode != 0 {
		t.Fatalf("gbc --json=false failed: %s", txtErr)
	}
	if !strings.Contains(txtOut, "OCode") || !strings.Contains(txtOut, "alice@corp.com") {
		t.Errorf("expected text table when CLI overrides --json=false, got:\n%s", txtOut)
	}
}

func TestE2ECommitGraphStatuses(t *testing.T) {
	repo := t.TempDir()
	gitRun(t, repo, nil, "init")
	gitRun(t, repo, nil, "config", "core.commitGraph", "true")
	gitRun(t, repo, nil, "config", "commitGraph.readChangedPaths", "true")

	writeFile(t, repo, "a.c", []byte("int x = 1;\n"))
	c1 := commitAll(t, repo, "Alice", "alice@corp.com", "init")
	writeFile(t, repo, "a.c", []byte("int x = 1;\nint y = 2;\n"))
	c2 := commitAll(t, repo, "Alice", "alice@corp.com", "second")

	runCheck := func(targetRepo string) (report.Report, string) {
		t.Helper()
		out, errOut, code := runGbc(t, nil, "--repo", targetRepo, "--no-config", "--author", "alice@corp.com", "--json")
		if code != 0 {
			t.Fatalf("gbc failed (code=%d): %s", code, errOut)
		}
		var rep report.Report
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatalf("unmarshal report: %v\n%s", err, out)
		}
		return rep, errOut
	}

	// 1. Missing commit-graph.
	_, errOut := runCheck(repo)
	if !strings.Contains(errOut, "no git commit-graph found") {
		t.Errorf("expected missing commit-graph warning, got: %q", errOut)
	}

	// 2. Single commit-graph without --changed-paths (no BIDX).
	gitRun(t, repo, nil, "commit-graph", "write", "--reachable")
	_, errOut = runCheck(repo)
	if !strings.Contains(errOut, "lacks changed-path Bloom filters") {
		t.Errorf("expected no-bloom warning for single graph, got: %q", errOut)
	}

	// 3. Split commit-graph without --changed-paths (no BIDX).
	if err := os.Remove(filepath.Join(repo, ".git", "objects", "info", "commit-graph")); err != nil {
		t.Fatal(err)
	}
	gitRun(t, repo, nil, "commit-graph", "write", "--reachable", "--split")
	_, errOut = runCheck(repo)
	if !strings.Contains(errOut, "lacks changed-path Bloom filters") {
		t.Errorf("expected no-bloom warning for split graph, got: %q", errOut)
	}

	// 4. Split commit-graph with --changed-paths (BIDX present).
	gitRun(t, repo, nil, "commit-graph", "write", "--reachable", "--changed-paths", "--split=replace")
	_, errOut = runCheck(repo)
	if strings.Contains(errOut, "warning:") {
		t.Errorf("unexpected warning for split BIDX graph: %q", errOut)
	}

	// 5. Single commit-graph with --changed-paths (BIDX present).
	gitRun(t, repo, nil, "commit-graph", "write", "--reachable", "--changed-paths")
	_, errOut = runCheck(repo)
	if strings.Contains(errOut, "warning:") {
		t.Errorf("unexpected warning for single BIDX graph: %q", errOut)
	}

	// 6. Disabled via git config even though BIDX commit-graph exists.
	gitRun(t, repo, nil, "config", "core.commitGraph", "false")
	_, errOut = runCheck(repo)
	if !strings.Contains(errOut, "disabled in git config") {
		t.Errorf("expected disabled warning for core.commitGraph=false, got: %q", errOut)
	}
	gitRun(t, repo, nil, "config", "core.commitGraph", "true")

	gitRun(t, repo, nil, "config", "commitGraph.readChangedPaths", "false")
	_, errOut = runCheck(repo)
	if !strings.Contains(errOut, "disabled in git config") {
		t.Errorf("expected disabled warning for commitGraph.readChangedPaths=false, got: %q", errOut)
	}
	gitRun(t, repo, nil, "config", "commitGraph.readChangedPaths", "true")

	// 7. Incompatible due to replace refs even though BIDX commit-graph exists.
	gitRun(t, repo, nil, "replace", c2, c1)
	_, errOut = runCheck(repo)
	if !strings.Contains(errOut, "grafts or replace objects") {
		t.Errorf("expected incompatible warning for replace ref, got: %q", errOut)
	}
	gitRun(t, repo, nil, "replace", "-d", c2)

	// 8. Incompatible due to active grafts file even though BIDX commit-graph exists.
	graftsPath := filepath.Join(repo, ".git", "info", "grafts")
	if err := os.WriteFile(graftsPath, []byte(c2+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, errOut = runCheck(repo)
	if !strings.Contains(errOut, "grafts or replace objects") {
		t.Errorf("expected incompatible warning for grafts file, got: %q", errOut)
	}
	if err := os.Remove(graftsPath); err != nil {
		t.Fatal(err)
	}

	// 9. Shallow repository: git commit-graph write silently does nothing and gbc warns accurately.
	shallowDir := filepath.Join(t.TempDir(), "shallow")
	gitRun(t, filepath.Dir(shallowDir), nil, "clone", "--depth", "1", "file://"+repo, shallowDir)
	gitRun(t, shallowDir, nil, "config", "core.commitGraph", "true")
	gitRun(t, shallowDir, nil, "config", "commitGraph.readChangedPaths", "true")
	gitRun(t, shallowDir, nil, "commit-graph", "write", "--reachable", "--changed-paths")
	rep, errOut := runCheck(shallowDir)
	if !strings.Contains(errOut, "repository is shallow") {
		t.Errorf("expected shallow warning, got: %q", errOut)
	}
	if rep.Total.SelfCode != 2 {
		t.Errorf("expected 2 self code lines in shallow clone, got %+v", rep.Total)
	}
}
