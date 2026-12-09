package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0x1306e6d/release-cli/internal/version"
)

func initTestRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mustRun(t, dir, "init", "-b", "main")
	mustRun(t, dir, "config", "user.email", "test@test.com")
	mustRun(t, dir, "config", "user.name", "Test")
	// Create initial commit.
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("# test"), 0644)
	mustRun(t, dir, "add", ".")
	mustRun(t, dir, "commit", "-m", "initial commit")
	return dir
}

func mustRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	if _, err := run(dir, args...); err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
}

func TestLatestSemverTag_NoTags(t *testing.T) {
	dir := initTestRepo(t)
	v, err := LatestSemverTag(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "0.0.0" {
		t.Errorf("got %q, want %q", v.String(), "0.0.0")
	}
}

func TestLatestSemverTag_WithTags(t *testing.T) {
	dir := initTestRepo(t)
	mustRun(t, dir, "tag", "-a", "v1.0.0", "-m", "v1.0.0")

	_ = os.WriteFile(filepath.Join(dir, "file.txt"), []byte("change"), 0644)
	mustRun(t, dir, "add", ".")
	mustRun(t, dir, "commit", "-m", "second commit")
	mustRun(t, dir, "tag", "-a", "v1.2.0", "-m", "v1.2.0")

	v, err := LatestSemverTag(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "1.2.0" {
		t.Errorf("got %q, want %q", v.String(), "1.2.0")
	}
}

func TestCreateTag(t *testing.T) {
	dir := initTestRepo(t)
	err := CreateTag(dir, "v2.0.0", "Release 2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	v, err := LatestSemverTag(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "2.0.0" {
		t.Errorf("got %q, want %q", v.String(), "2.0.0")
	}
}

func TestLogBetween(t *testing.T) {
	dir := initTestRepo(t)
	mustRun(t, dir, "tag", "-a", "v1.0.0", "-m", "v1.0.0")

	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0644)
	mustRun(t, dir, "add", ".")
	mustRun(t, dir, "commit", "-m", "feat: add feature A")

	_ = os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b"), 0644)
	mustRun(t, dir, "add", ".")
	mustRun(t, dir, "commit", "-m", "fix: fix bug B")

	commits, err := LogBetween(dir, "v1.0.0", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(commits) != 2 {
		t.Fatalf("got %d commits, want 2", len(commits))
	}
}

func TestLatestSemverTag_WithPrefix(t *testing.T) {
	dir := initTestRepo(t)
	mustRun(t, dir, "tag", "-a", "v1.0.0", "-m", "root v1.0.0")
	mustRun(t, dir, "tag", "-a", "cli/v0.5.0", "-m", "cli v0.5.0")
	mustRun(t, dir, "tag", "-a", "cli/v1.1.0", "-m", "cli v1.1.0")
	mustRun(t, dir, "tag", "-a", "lib/v2.0.0", "-m", "lib v2.0.0")

	// Without prefix: should return v1.0.0 (unprefixed tags only).
	v, err := LatestSemverTag(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "1.0.0" {
		t.Errorf("no prefix: got %q, want %q", v.String(), "1.0.0")
	}

	// With "cli" prefix: should return 1.1.0.
	v, err = LatestSemverTag(dir, "cli")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "1.1.0" {
		t.Errorf("cli prefix: got %q, want %q", v.String(), "1.1.0")
	}

	// With "lib" prefix: should return 2.0.0.
	v, err = LatestSemverTag(dir, "lib")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "2.0.0" {
		t.Errorf("lib prefix: got %q, want %q", v.String(), "2.0.0")
	}

	// With unknown prefix: should return 0.0.0.
	v, err = LatestSemverTag(dir, "unknown")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "0.0.0" {
		t.Errorf("unknown prefix: got %q, want %q", v.String(), "0.0.0")
	}
}

func TestNamespacedTagString(t *testing.T) {
	v, _ := version.Parse("v1.2.3")

	if got := NamespacedTagString("", v); got != "v1.2.3" {
		t.Errorf("empty prefix: got %q, want %q", got, "v1.2.3")
	}
	if got := NamespacedTagString("cli", v); got != "cli/v1.2.3" {
		t.Errorf("cli prefix: got %q, want %q", got, "cli/v1.2.3")
	}
	if got := NamespacedTagString("workflow/sub", v); got != "workflow/sub/v1.2.3" {
		t.Errorf("nested prefix: got %q, want %q", got, "workflow/sub/v1.2.3")
	}
}

func TestLatestSemverTagWithFormat(t *testing.T) {
	dir := initTestRepo(t)
	mustRun(t, dir, "tag", "-a", "release-1.2.0", "-m", "release")
	mustRun(t, dir, "tag", "-a", "release-1.3.0", "-m", "release")
	v, err := LatestSemverTagWithFormat(dir, "", "release-{{ .Version }}")
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "1.3.0" {
		t.Errorf("got %q, want 1.3.0", v.String())
	}
}

func TestPushWithOptionsRemoteWithoutAtomicSupport(t *testing.T) {
	dir := initTestRepo(t)
	bare := t.TempDir()
	mustRun(t, bare, "init", "--bare")
	mustRun(t, bare, "config", "receive.advertiseAtomic", "false")
	mustRun(t, dir, "remote", "add", "release", bare)
	if err := PushWithOptions(dir, "release", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := run(bare, "show-ref", "--verify", "refs/heads/main"); err != nil {
		t.Fatalf("configured remote did not receive branch: %v", err)
	}
	mustRun(t, dir, "tag", "v1.0.0")
	if err := PushWithOptions(dir, "release", nil, "v1.0.0"); err == nil {
		t.Fatal("expected tagged push to fail on remote without atomic support")
	}
}

func TestPushWithOptionsRejectsReleaseWhenOneTagIsRejected(t *testing.T) {
	dir := initTestRepo(t)
	bare := t.TempDir()
	mustRun(t, bare, "init", "--bare")
	mustRun(t, dir, "remote", "add", "origin", bare)
	mustRun(t, dir, "push", "origin", "HEAD")
	before, err := run(bare, "show-ref")
	if err != nil {
		t.Fatal(err)
	}

	mustRun(t, dir, "commit", "--allow-empty", "-m", "release")
	mustRun(t, dir, "tag", "cli/v1.0.0")
	mustRun(t, dir, "tag", "lib/v1.0.0")
	hooks := t.TempDir()
	mustRun(t, bare, "config", "core.hooksPath", hooks)
	if err := os.WriteFile(filepath.Join(hooks, "update"), []byte("#!/bin/sh\n[ \"$1\" != refs/tags/lib/v1.0.0 ]\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := PushWithOptions(dir, "origin", nil, "cli/v1.0.0", "lib/v1.0.0"); err == nil {
		t.Fatal("expected push to fail when the remote rejects a tag")
	}

	after, err := run(bare, "show-ref")
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Errorf("remote refs changed after rejected push:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestLogBetween_WithPathFilter(t *testing.T) {
	dir := initTestRepo(t)
	mustRun(t, dir, "tag", "-a", "v1.0.0", "-m", "v1.0.0")

	// Create file in cli/ subdirectory.
	_ = os.MkdirAll(filepath.Join(dir, "cli"), 0755)
	_ = os.WriteFile(filepath.Join(dir, "cli", "main.go"), []byte("package cli"), 0644)
	mustRun(t, dir, "add", ".")
	mustRun(t, dir, "commit", "-m", "feat: add cli module")

	// Create file in lib/ subdirectory.
	_ = os.MkdirAll(filepath.Join(dir, "lib"), 0755)
	_ = os.WriteFile(filepath.Join(dir, "lib", "lib.go"), []byte("package lib"), 0644)
	mustRun(t, dir, "add", ".")
	mustRun(t, dir, "commit", "-m", "feat: add lib module")

	// Create file at root.
	_ = os.WriteFile(filepath.Join(dir, "root.go"), []byte("package main"), 0644)
	mustRun(t, dir, "add", ".")
	mustRun(t, dir, "commit", "-m", "fix: fix root")

	// Without filter: all 3 commits.
	all, err := LogBetween(dir, "v1.0.0", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Errorf("no filter: got %d commits, want 3", len(all))
	}

	// Filter to cli/: should get 1 commit.
	cliCommits, err := LogBetween(dir, "v1.0.0", "HEAD", "cli")
	if err != nil {
		t.Fatal(err)
	}
	if len(cliCommits) != 1 {
		t.Errorf("cli filter: got %d commits, want 1", len(cliCommits))
	}

	// Filter to lib/: should get 1 commit.
	libCommits, err := LogBetween(dir, "v1.0.0", "HEAD", "lib")
	if err != nil {
		t.Fatal(err)
	}
	if len(libCommits) != 1 {
		t.Errorf("lib filter: got %d commits, want 1", len(libCommits))
	}
}

func TestCreateCommit(t *testing.T) {
	dir := initTestRepo(t)
	path := filepath.Join(dir, "new.txt")
	_ = os.WriteFile(path, []byte("new file"), 0644)

	err := CreateCommit(dir, "add new file", "new.txt")
	if err != nil {
		t.Fatal(err)
	}

	// Verify commit was made.
	out, err := run(dir, "log", "--oneline", "-1")
	if err != nil {
		t.Fatal(err)
	}
	if out == "" {
		t.Error("expected commit log output")
	}
}

func TestCreateCommit_RejectsUnexpectedFiles(t *testing.T) {
	dir := initTestRepo(t)
	_ = os.WriteFile(filepath.Join(dir, "version.txt"), []byte("1.0.1"), 0644)
	_ = os.WriteFile(filepath.Join(dir, "build.out"), []byte("artifact"), 0644)

	err := CreateCommit(dir, "Release 1.0.1", "version.txt")
	if err == nil || !strings.Contains(err.Error(), "build.out") {
		t.Fatalf("expected unexpected file error, got %v", err)
	}
}
