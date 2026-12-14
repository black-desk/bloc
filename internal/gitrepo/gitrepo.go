// SPDX-FileCopyrightText: 2026 Chen Linxuan <me@black-desk.cn>
//
// SPDX-License-Identifier: GPL-3.0-or-later

// Package gitrepo wraps git CLI operations needed by gbc.
package gitrepo

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/black-desk/gbc/internal/blame"
)

// Repo represents a git repository (working tree or bare).
type Repo struct {
	Root   string
	GitBin string
	Bare   bool
}

// TreeEntry is one entry from git ls-tree.
type TreeEntry struct {
	Mode string
	Type string
	SHA  string
	Path string
}

// Open opens the git repository containing path (working tree or bare).
func Open(path, gitBin string) (*Repo, error) {
	if gitBin == "" {
		gitBin = "git"
	}
	if _, err := exec.LookPath(gitBin); err != nil {
		return nil, fmt.Errorf("git not found: %w", err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	out, err := runGit(gitBin, abs, "rev-parse", "--show-toplevel")
	if err == nil {
		root := strings.TrimSpace(out)
		if root != "" {
			return &Repo{Root: root, GitBin: gitBin, Bare: false}, nil
		}
	}

	bareOut, bareErr := runGit(gitBin, abs, "rev-parse", "--is-bare-repository")
	if bareErr == nil && strings.TrimSpace(bareOut) == "true" {
		return &Repo{Root: abs, GitBin: gitBin, Bare: true}, nil
	}

	return nil, fmt.Errorf("%s is not a git repository", path)
}

// ResolveRef resolves ref to a full commit SHA.
func (r *Repo) ResolveRef(ref string) (string, error) {
	out, err := runGit(r.GitBin, r.Root, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve ref %q: %w", ref, err)
	}
	return strings.TrimSpace(out), nil
}

// ConfigGet returns the value of a git config key, or "" if unset.
func (r *Repo) ConfigGet(key string) string {
	out, err := runGit(r.GitBin, r.Root, "config", "--get", key)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (r *Repo) configGetBool(key string) (bool, bool) {
	out, err := runGit(r.GitBin, r.Root, "config", "--type=bool", "--get", key)
	if err != nil {
		return false, false
	}
	switch strings.TrimSpace(out) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}

// CommitGraphStatus describes whether Git can use a commit-graph with
// changed-path Bloom filters (BIDX chunk) for this repository.
type CommitGraphStatus int

const (
	// CommitGraphReady means Git can use a commit-graph containing BIDX chunks.
	CommitGraphReady CommitGraphStatus = iota
	// CommitGraphMissing means no valid commit-graph file was found.
	CommitGraphMissing
	// CommitGraphNoBloom means a commit-graph exists but lacks BIDX chunks
	// (written without --changed-paths).
	CommitGraphNoBloom
	// CommitGraphShallow means the repository is shallow, where Git neither
	// writes nor reads commit-graph files.
	CommitGraphShallow
	// CommitGraphIncompatible means repository features (grafts or replace
	// objects) prevent Git from using commit-graph files.
	CommitGraphIncompatible
	// CommitGraphDisabled means Git config disables commit-graph or
	// changed-path Bloom filters.
	CommitGraphDisabled
)

// CommitGraphStatus reports whether Git can use a commit-graph containing
// changed-path Bloom filters (BIDX chunk, i.e. --changed-paths) for this
// repository, and why not when unavailable.
func (r *Repo) CommitGraphStatus() CommitGraphStatus {
	if v, ok := r.configGetBool("core.commitGraph"); ok && !v {
		return CommitGraphDisabled
	}
	if v, ok := r.configGetBool("commitGraph.readChangedPaths"); ok && !v {
		return CommitGraphDisabled
	}
	if out, err := runGit(r.GitBin, r.Root, "rev-parse", "--is-shallow-repository"); err == nil && strings.TrimSpace(out) == "true" {
		return CommitGraphShallow
	}
	out, err := runGit(r.GitBin, r.Root, "rev-parse", "--git-common-dir")
	if err != nil {
		return CommitGraphMissing
	}
	gitDir := strings.TrimSpace(out)
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(r.Root, gitDir)
	}
	graftPath := os.Getenv("GIT_GRAFT_FILE")
	if graftPath == "" {
		graftPath = filepath.Join(gitDir, "info", "grafts")
	}
	if hasActiveGrafts(graftPath) {
		return CommitGraphIncompatible
	}
	if os.Getenv("GIT_NO_REPLACE_OBJECTS") == "" {
		if useReplace, ok := r.configGetBool("core.useReplaceRefs"); !ok || useReplace {
			if repOut, repErr := runGit(r.GitBin, r.Root, "for-each-ref", "--count=1", "refs/replace/"); repErr == nil && strings.TrimSpace(repOut) != "" {
				return CommitGraphIncompatible
			}
		}
	}
	objDir := os.Getenv("GIT_OBJECT_DIRECTORY")
	if objDir == "" {
		objDir = filepath.Join(gitDir, "objects")
	} else if !filepath.IsAbs(objDir) {
		objDir = filepath.Join(r.Root, objDir)
	}
	single := filepath.Join(objDir, "info", "commit-graph")
	if valid, hasBloom := inspectCommitGraph(single); valid {
		if hasBloom {
			return CommitGraphReady
		}
		return CommitGraphNoBloom
	}
	chainPath := filepath.Join(objDir, "info", "commit-graphs", "commit-graph-chain")
	data, err := os.ReadFile(chainPath)
	if err != nil {
		return CommitGraphMissing
	}
	graphsDir := filepath.Dir(chainPath)
	foundAny := false
	allBloom := true
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		h := strings.TrimSpace(line)
		if h == "" {
			continue
		}
		foundAny = true
		valid, hasBloom := inspectCommitGraph(filepath.Join(graphsDir, "graph-"+h+".graph"))
		if !valid {
			return CommitGraphMissing
		}
		if !hasBloom {
			allBloom = false
		}
	}
	if !foundAny {
		return CommitGraphMissing
	}
	if allBloom {
		return CommitGraphReady
	}
	return CommitGraphNoBloom
}

func hasActiveGrafts(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		s := strings.TrimSpace(line)
		if s != "" && !strings.HasPrefix(s, "#") {
			return true
		}
	}
	return false
}

// inspectCommitGraph validates the CGPH header and checks its chunk table
// for the "BIDX" (changed-path Bloom filter index) chunk.
func inspectCommitGraph(path string) (valid bool, hasBloom bool) {
	f, err := os.Open(path)
	if err != nil {
		return false, false
	}
	defer f.Close()

	var hdr [8]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return false, false
	}
	if string(hdr[0:4]) != "CGPH" {
		return false, false
	}
	numChunks := int(hdr[6])
	if numChunks <= 0 {
		return false, false
	}
	toc := make([]byte, numChunks*12)
	if _, err := io.ReadFull(f, toc); err != nil {
		return false, false
	}
	for i := 0; i < numChunks; i++ {
		if string(toc[i*12:i*12+4]) == "BIDX" {
			return true, true
		}
	}
	return true, false
}

// PrefilterHooks provides optional progress callbacks for PrefilterCandidatePaths.
type PrefilterHooks struct {
	OnCommit  func()
	OnLogDone func()
	// OnRenameStart is called before rename tracing. When total > 0, progress
	// is determinate (rev-list per path); when total == 0, progress is
	// indeterminate (single-pass git log --diff-filter=R).
	OnRenameStart func(total int)
	OnRenameStep  func()
	OnRenameDone  func()
}

// PrefilterCandidatePaths uses `git log --use-mailmap --author=...` to find
// repository paths at commit sha that could possibly have lines attributed to
// any of authorPatterns. Commits in skipCommits are skipped. Paths touched by matching
// commits that no longer exist at sha are traced forward for renames.
func (r *Repo) PrefilterCandidatePaths(
	sha string,
	authorPatterns []string,
	skipCommits map[string]struct{},
	headPaths map[string]struct{},
	jobs int,
	hasCommitGraph bool,
	hooks *PrefilterHooks,
) (map[string]struct{}, error) {
	authorRe := buildAuthorEmailRegex(authorPatterns)
	if authorRe == "" {
		return map[string]struct{}{}, nil
	}

	cmd := exec.Command(r.GitBin, "-C", r.Root,
		"log", sha,
		"--use-mailmap",
		"--regexp-ignore-case",
		"--extended-regexp",
		"--author="+authorRe,
		"--format=COMMIT:%H",
		"--name-only",
		"-z",
		"-m",
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("git log prefilter: %w", err)
	}

	candidates := make(map[string]struct{})
	missing := make(map[string]struct{})

	br := bufio.NewReaderSize(stdout, 128*1024)
	skipCur := false
	var matchedCommits []string
	for {
		tok, rerr := br.ReadBytes(0)
		if len(tok) > 0 && tok[len(tok)-1] == 0 {
			tok = tok[:len(tok)-1]
		}
		if len(tok) > 0 {
			s := string(tok)
			for {
				trimmed := strings.TrimLeft(s, "\r\n")
				if !strings.HasPrefix(trimmed, "COMMIT:") {
					break
				}
				rest := trimmed[len("COMMIT:"):]
				var header string
				if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
					header = strings.TrimSpace(rest[:nl])
					s = strings.TrimLeft(rest[nl+1:], "\r\n")
				} else {
					header = strings.TrimSpace(rest)
					s = ""
				}
				if header != "" {
					_, skipCur = skipCommits[header]
					if !skipCur {
						matchedCommits = append(matchedCommits, header)
					}
				}
				if hooks != nil && hooks.OnCommit != nil {
					hooks.OnCommit()
				}
				if s == "" {
					break
				}
			}
			s = strings.TrimLeft(s, "\r\n")
			if !skipCur && s != "" {
				if _, ok := headPaths[s]; ok {
					candidates[s] = struct{}{}
				} else {
					missing[s] = struct{}{}
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = cmd.Wait()
			return nil, fmt.Errorf("read git log prefilter: %w", rerr)
		}
	}
	if hooks != nil && hooks.OnLogDone != nil {
		hooks.OnLogDone()
	}
	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("git log prefilter: %s", firstLine(stderr.String(), err.Error()))
	}

	// Trace missing paths forward for renames:
	// - With commit-graph: parallel rev-list -n 1 + diff-tree -M per path.
	// - Without commit-graph: single-pass git log --diff-filter=R + BFS.
	if len(missing) > 0 {
		if hasCommitGraph {
			if hooks != nil && hooks.OnRenameStart != nil {
				hooks.OnRenameStart(len(missing))
			}
			if jobs <= 0 {
				jobs = 1
			}
			if jobs > len(missing) {
				jobs = len(missing)
			}
			workCh := make(chan string, len(missing))
			for p := range missing {
				workCh <- p
			}
			close(workCh)

			var mu sync.Mutex
			var wg sync.WaitGroup
			for w := 0; w < jobs; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for p := range workCh {
						if dest, ok := r.traceRenameForward(sha, p, headPaths); ok {
							mu.Lock()
							candidates[dest] = struct{}{}
							mu.Unlock()
						}
						if hooks != nil && hooks.OnRenameStep != nil {
							hooks.OnRenameStep()
						}
					}
				}()
			}
			wg.Wait()
			if hooks != nil && hooks.OnRenameDone != nil {
				hooks.OnRenameDone()
			}
		} else {
			if hooks != nil && hooks.OnRenameStart != nil {
				hooks.OnRenameStart(0)
			}
			baseSHA := r.findCommonBase(matchedCommits)
			renameGraph, err := r.buildRenameGraph(sha, baseSHA, hooks)
			if hooks != nil && hooks.OnRenameDone != nil {
				hooks.OnRenameDone()
			}
			if err != nil {
				return nil, err
			}
			visited := make(map[string]struct{}, len(missing))
			queue := make([]string, 0, len(missing))
			for p := range missing {
				visited[p] = struct{}{}
				queue = append(queue, p)
			}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				for _, next := range renameGraph[cur] {
					if _, ok := headPaths[next]; ok {
						candidates[next] = struct{}{}
					}
					if _, seen := visited[next]; !seen {
						visited[next] = struct{}{}
						queue = append(queue, next)
					}
				}
			}
		}
	}

	return candidates, nil
}

func (r *Repo) traceRenameForward(sha, startPath string, headPaths map[string]struct{}) (string, bool) {
	cur := startPath
	visited := map[string]struct{}{cur: {}}
	for step := 0; step < 20; step++ {
		cmd := exec.Command(r.GitBin, "-C", r.Root, "rev-list", "-n", "1", sha, "--", cur)
		cmd.Env = append(os.Environ(), "GIT_LITERAL_PATHSPECS=1")
		out, err := cmd.Output()
		if err != nil {
			return "", false
		}
		lastCommit := strings.TrimSpace(string(out))
		if lastCommit == "" {
			return "", false
		}

		dt := exec.Command(r.GitBin, "-C", r.Root,
			"diff-tree", "-r", "-m", "-M", "-z", "--name-status", "--no-commit-id", lastCommit)
		dtOut, err := dt.Output()
		if err != nil {
			return "", false
		}
		next, renamed := findRenameTarget(dtOut, cur)
		if !renamed {
			return "", false
		}
		if _, ok := headPaths[next]; ok {
			return next, true
		}
		if _, seen := visited[next]; seen {
			return "", false
		}
		visited[next] = struct{}{}
		cur = next
	}
	return "", false
}

func findRenameTarget(data []byte, oldPath string) (string, bool) {
	parts := bytes.Split(data, []byte{0})
	for i := 0; i < len(parts); {
		status := string(parts[i])
		if status == "" {
			i++
			continue
		}
		if strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C") {
			if i+2 >= len(parts) {
				break
			}
			src := string(parts[i+1])
			dst := string(parts[i+2])
			if strings.HasPrefix(status, "R") && src == oldPath {
				return dst, true
			}
			i += 3
		} else {
			i += 2
		}
	}
	return "", false
}

// findCommonBase computes a topological lower-bound commit that is an ancestor
// of all commits (or "" if none exists, e.g. root commit / unrelated histories).
func (r *Repo) findCommonBase(commits []string) string {
	if len(commits) == 0 {
		return ""
	}
	if len(commits) == 1 {
		out, err := runGit(r.GitBin, r.Root, "rev-parse", "--verify", commits[0]+"^")
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}

	const chunkSize = 200
	base := commits[0]
	for i := 1; i < len(commits); i += chunkSize - 1 {
		end := i + chunkSize - 1
		if end > len(commits) {
			end = len(commits)
		}
		args := make([]string, 0, 2+(end-i)+1)
		args = append(args, "merge-base", "--octopus", base)
		args = append(args, commits[i:end]...)
		out, err := runGit(r.GitBin, r.Root, args...)
		if err != nil {
			return ""
		}
		base = strings.TrimSpace(out)
		if base == "" {
			return ""
		}
	}
	// Use base^ if available so a rename in base itself isn't excluded; if base
	// is a root commit, return "" to scan full history.
	out, err := runGit(r.GitBin, r.Root, "rev-parse", "--verify", base+"^")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func (r *Repo) buildRenameGraph(sha, baseSHA string, hooks *PrefilterHooks) (map[string][]string, error) {
	args := []string{
		"-C", r.Root,
		"log", sha,
	}
	if baseSHA != "" {
		args = append(args, "^"+baseSHA)
	}
	args = append(args,
		"--diff-filter=R",
		"-M",
		"--no-merges",
		"--name-status",
		"-z",
		"--format=",
	)

	cmd := exec.Command(r.GitBin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("git log renames: %w", err)
	}

	graph := make(map[string][]string)
	br := bufio.NewReaderSize(stdout, 128*1024)
	readTok := func() (string, error) {
		b, err := br.ReadBytes(0)
		if len(b) > 0 && b[len(b)-1] == 0 {
			b = b[:len(b)-1]
		}
		return strings.TrimLeft(string(b), "\r\n"), err
	}

	for {
		status, err := readTok()
		if status == "" {
			if err == io.EOF {
				break
			}
			if err != nil {
				_ = cmd.Wait()
				return nil, fmt.Errorf("read git log renames: %w", err)
			}
			continue
		}
		if strings.HasPrefix(status, "R") {
			src, err1 := readTok()
			dst, err2 := readTok()
			if src != "" && dst != "" {
				graph[src] = append(graph[src], dst)
				if hooks != nil && hooks.OnRenameStep != nil {
					hooks.OnRenameStep()
				}
			}
			if err1 == io.EOF || err2 == io.EOF {
				break
			}
			if err1 != nil {
				_ = cmd.Wait()
				return nil, fmt.Errorf("read git log renames: %w", err1)
			}
			if err2 != nil {
				_ = cmd.Wait()
				return nil, fmt.Errorf("read git log renames: %w", err2)
			}
		} else {
			// Non-rename status (shouldn't appear with --diff-filter=R, skip 1 path token).
			_, err1 := readTok()
			if err1 == io.EOF {
				break
			}
			if err1 != nil {
				_ = cmd.Wait()
				return nil, fmt.Errorf("read git log renames: %w", err1)
			}
		}
	}

	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("git log renames: %s", firstLine(stderr.String(), err.Error()))
	}
	return graph, nil
}

func buildAuthorEmailRegex(patterns []string) string {
	var parts []string
	seen := make(map[string]struct{}, len(patterns))
	for _, p := range patterns {
		p = blame.NormalizePattern(p)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		parts = append(parts, blame.GlobToERE(p))
	}
	if len(parts) == 0 {
		return ""
	}
	return `<(` + strings.Join(parts, "|") + `)>`
}

// LsTree lists all tree entries at commit sha.
func (r *Repo) LsTree(sha string) ([]TreeEntry, error) {
	cmd := exec.Command(r.GitBin, "-C", r.Root, "ls-tree", "-r", "-z", "--full-tree", sha)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git ls-tree: %s", firstLine(stderr.String(), err.Error()))
	}

	raw := stdout.Bytes()
	var entries []TreeEntry
	for len(raw) > 0 {
		idx := bytes.IndexByte(raw, 0)
		var rec []byte
		if idx < 0 {
			rec = raw
			raw = nil
		} else {
			rec = raw[:idx]
			raw = raw[idx+1:]
		}
		if len(rec) == 0 {
			continue
		}
		tab := bytes.IndexByte(rec, '\t')
		if tab < 0 {
			continue
		}
		meta := strings.Fields(string(rec[:tab]))
		if len(meta) != 3 {
			continue
		}
		entries = append(entries, TreeEntry{
			Mode: meta[0],
			Type: meta[1],
			SHA:  meta[2],
			Path: string(rec[tab+1:]),
		})
	}
	return entries, nil
}

// ReadBlobs streams the contents of entries using `git cat-file --batch` and
// invokes fn for each blob in order.
func (r *Repo) ReadBlobs(entries []TreeEntry, fn func(entry TreeEntry, content []byte) error) error {
	if len(entries) == 0 {
		return nil
	}

	cmd := exec.Command(r.GitBin, "-C", r.Root, "cat-file", "--batch")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("git cat-file --batch: %w", err)
	}

	// Feed SHAs in a goroutine to avoid pipe deadlock.
	writeErrCh := make(chan error, 1)
	go func() {
		bw := bufio.NewWriter(stdin)
		for _, e := range entries {
			if _, err := bw.WriteString(e.SHA + "\n"); err != nil {
				writeErrCh <- err
				_ = stdin.Close()
				return
			}
		}
		if err := bw.Flush(); err != nil {
			writeErrCh <- err
			_ = stdin.Close()
			return
		}
		writeErrCh <- stdin.Close()
	}()

	br := bufio.NewReaderSize(stdout, 256*1024)
	for _, e := range entries {
		hdr, err := br.ReadString('\n')
		if err != nil {
			_ = cmd.Wait()
			return fmt.Errorf("cat-file header for %s: %w", e.Path, err)
		}
		hdr = strings.TrimRight(hdr, "\r\n")
		parts := strings.Split(hdr, " ")
		if len(parts) < 3 || parts[1] == "missing" {
			_ = cmd.Wait()
			return fmt.Errorf("cat-file missing object %s (%s)", e.SHA, e.Path)
		}
		size, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil {
			_ = cmd.Wait()
			return fmt.Errorf("cat-file size for %s: %w", e.Path, err)
		}

		content := make([]byte, size)
		if _, err := io.ReadFull(br, content); err != nil {
			_ = cmd.Wait()
			return fmt.Errorf("read %s: %w", e.Path, err)
		}
		// Consume trailing LF after object content.
		if _, err := br.ReadByte(); err != nil {
			_ = cmd.Wait()
			return fmt.Errorf("cat-file trailing newline for %s: %w", e.Path, err)
		}
		if err := fn(e, content); err != nil {
			_ = cmd.Wait()
			return err
		}
	}

	writeErr := <-writeErrCh
	waitErr := cmd.Wait()
	if writeErr != nil {
		return fmt.Errorf("cat-file stdin: %w", writeErr)
	}
	if waitErr != nil {
		return fmt.Errorf("git cat-file --batch: %s", firstLine(stderr.String(), waitErr.Error()))
	}
	return nil
}

// Blame runs `git blame --porcelain` on relPath at commit sha and returns raw stdout.
func (r *Repo) Blame(sha, relPath, ignoreRevsFile string) ([]byte, error) {
	args := []string{"-C", r.Root, "blame", "--porcelain"}
	if ignoreRevsFile != "" {
		args = append(args, "--ignore-revs-file="+ignoreRevsFile)
	}
	args = append(args, sha, "--", relPath)

	cmd := exec.Command(r.GitBin, args...)
	cmd.Env = append(os.Environ(), "GIT_LITERAL_PATHSPECS=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git blame %s: %s", relPath, firstLine(stderr.String(), err.Error()))
	}
	return stdout.Bytes(), nil
}

func runGit(gitBin, dir string, args ...string) (string, error) {
	full := append([]string{"-C", dir}, args...)
	cmd := exec.Command(gitBin, full...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s", firstLine(stderr.String(), err.Error()))
	}
	return stdout.String(), nil
}

func firstLine(s, fallback string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return fallback
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}
