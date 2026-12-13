package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bloc/internal/report"
)

func requireTools(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}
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

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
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

func TestEndToEndBlameIgnoreAndExclude(t *testing.T) {
	requireTools(t)
	repo := t.TempDir()
	gitRun(t, repo, nil, "init")

	// Commit 1 (root): Alice (corp.com) creates app.c
	writeFile(t, repo, "src/app.c", strings.Join([]string{
		"// header comment",
		"",
		"int add(int a, int b) {",
		"    return a + b;",
		"}",
		"",
	}, "\n"))
	rootSHA := commitAll(t, repo, "Alice", "alice@corp.com", "initial commit")

	// Commit 2: Bob (external.org) edits line 4
	writeFile(t, repo, "src/app.c", strings.Join([]string{
		"// header comment",
		"",
		"int add(int a, int b) {",
		"    return a + b + 1;",
		"}",
		"",
	}, "\n"))
	_ = commitAll(t, repo, "Bob", "bob@external.org", "bob change")

	// Commit 3: Alice reformats Bob's line (spacing change)
	writeFile(t, repo, "src/app.c", strings.Join([]string{
		"// header comment",
		"",
		"int add(int a, int b) {",
		"    return (a + b + 1);",
		"}",
		"",
	}, "\n"))
	fmtSHA := commitAll(t, repo, "Alice", "alice@corp.com", "format code")

	// Commit 4: Carol (corp.com.cn) imports third-party vendor.c
	writeFile(t, repo, "third_party/vendor.c", strings.Join([]string{
		"// vendor comment",
		"int v(void) {",
		"    return 42;",
		"}",
		"",
	}, "\n"))
	vendorSHA := commitAll(t, repo, "Carol", "carol@corp.com.cn", "import vendor")

	// Commit 5: Dave (eng.corp.com) adds a shell script with shebang
	writeFile(t, repo, "scripts/run.sh", strings.Join([]string{
		"#!/bin/sh",
		"# run script",
		"",
		"echo ok",
		"",
	}, "\n"))
	_ = commitAll(t, repo, "Dave", "dave@eng.corp.com", "add script")

	// Run 1: ignore formatting commit + exclude vendor commit + email glob patterns
	var out, errBuf bytes.Buffer
	code := run([]string{
		"--repo", repo,
		"--author", "alice@corp.com,*@corp.com.cn,*@*.corp.com",
		"--ignore-rev", fmtSHA,
		"--exclude-commit", vendorSHA,
		"--by-file",
		"--by-author",
		"--json",
	}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("run failed (exit %d): %s", code, errBuf.String())
	}

	var rep report.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, out.String())
	}

	byPath := map[string]report.FileRow{}
	for _, f := range rep.Files {
		byPath[f.Path] = f
	}

	// src/app.c: 1 blank (Alice), 1 comment (Alice), 3 code (2 Alice, 1 Bob because fmtSHA was ignored)
	app := byPath["src/app.c"]
	if app.Blank != 1 || app.SelfBlank != 1 ||
		app.Comment != 1 || app.SelfComment != 1 ||
		app.Code != 3 || app.SelfCode != 2 {
		t.Errorf("src/app.c = %+v, want blank=1/1 comment=1/1 code=3/2", app)
	}

	// third_party/vendor.c: excluded commit -> all self counts 0 despite Carol@corp.com.cn
	ven := byPath["third_party/vendor.c"]
	if ven.Code != 3 || ven.SelfCode != 0 || ven.SelfComment != 0 {
		t.Errorf("third_party/vendor.c = %+v, want code=3 self=0", ven)
	}

	// scripts/run.sh: 4 lines total (1 blank, rest comment/code), all Dave@eng.corp.com (subdomain match)
	sh := byPath["scripts/run.sh"]
	if sh.Blank != 1 || sh.SelfBlank != 1 ||
		sh.SelfComment != sh.Comment || sh.SelfCode != sh.Code ||
		sh.TotalLines != 4 || sh.SelfTotal != 4 {
		t.Errorf("scripts/run.sh = %+v, want all 4 lines self-developed (blank=1)", sh)
	}

	// Per-author breakdown: alice@corp.com (app.c: 1 blank, 1 comment, 2 code) and dave@eng.corp.com (run.sh: 4 lines)
	if len(rep.Authors) != 2 {
		t.Fatalf("got %d authors (%+v), want 2", len(rep.Authors), rep.Authors)
	}
	byAuthor := map[string]report.AuthorRow{}
	for _, a := range rep.Authors {
		byAuthor[a.Author] = a
	}
	if a := byAuthor["alice@corp.com"]; a.Files != 1 || a.Blank != 1 || a.Comment != 1 || a.Code != 2 {
		t.Errorf("alice@corp.com = %+v, want files=1 blank=1 comment=1 code=2", a)
	}
	if d := byAuthor["dave@eng.corp.com"]; d.Files != 1 || d.TotalLines != 4 {
		t.Errorf("dave@eng.corp.com = %+v, want files=1 total=4", d)
	}

	// Commit 6: Bob renames src/app.c -> src/renamed_app.c (tests prefilter rename tracking)
	gitRun(t, repo, nil, "mv", "src/app.c", "src/renamed_app.c")
	_ = commitAll(t, repo, "Bob", "bob@external.org", "rename app.c")

	// Run 2: prefilter (default) vs --no-prefilter must produce identical results on renamed file
	out.Reset()
	errBuf.Reset()
	code = run([]string{
		"--repo", repo,
		"--author", "alice@corp.com,*@corp.com.cn,*@*.corp.com",
		"--ignore-rev", fmtSHA,
		"--exclude-commit", vendorSHA,
		"--by-file",
		"--json",
	}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("run2 failed (exit %d): %s", code, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "commit-graph") {
		t.Errorf("expected commit-graph warning in stderr, got: %q", errBuf.String())
	}
	var rep2 report.Report
	if err := json.Unmarshal(out.Bytes(), &rep2); err != nil {
		t.Fatalf("unmarshal json2: %v", err)
	}

	var outFull, errFull bytes.Buffer
	code = run([]string{
		"--repo", repo,
		"--author", "alice@corp.com,*@corp.com.cn,*@*.corp.com",
		"--ignore-rev", fmtSHA,
		"--exclude-commit", vendorSHA,
		"--no-prefilter",
		"--by-file",
		"--json",
	}, &outFull, &errFull)
	if code != 0 {
		t.Fatalf("run2 (--no-prefilter) failed (exit %d): %s", code, errFull.String())
	}
	var repFull report.Report
	if err := json.Unmarshal(outFull.Bytes(), &repFull); err != nil {
		t.Fatalf("unmarshal jsonFull: %v", err)
	}
	if rep2.Total != repFull.Total {
		t.Errorf("prefilter total %+v != --no-prefilter total %+v", rep2.Total, repFull.Total)
	}
	if repFull.Diagnostics.ExcludedCommitLines != 4 {
		t.Errorf("repFull ExcludedCommitLines = %d, want 4", repFull.Diagnostics.ExcludedCommitLines)
	}
	_ = rootSHA
}

