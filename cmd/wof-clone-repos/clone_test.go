package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/go-github/v74/github"
)

func TestClonePullsUpstreamDeletion(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required for the clone test")
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")

	source := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = source
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-b", "master")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.org")
	if err := os.WriteFile(filepath.Join(source, "obsolete.txt"), []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	git("add", "obsolete.txt")
	git("commit", "-m", "Add a tracked file")

	dest := t.TempDir()
	repo := &github.Repository{Name: github.Ptr("demo"), CloneURL: github.Ptr(source)}
	throttle := make(chan bool, 1)
	throttle <- true
	clone := func() {
		t.Helper()
		var wg sync.WaitGroup
		wg.Add(1)
		if err := Clone(dest, repo, false, throttle, &wg, false, false); err != nil {
			t.Fatal(err)
		}
	}
	clone()
	local := filepath.Join(dest, repo.GetName())
	obsolete := filepath.Join(local, "obsolete.txt")
	if _, err := os.Stat(obsolete); err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(local, "notes.txt")
	if err := os.WriteFile(notes, []byte("local"), 0644); err != nil {
		t.Fatal(err)
	}

	git("rm", "obsolete.txt")
	git("commit", "-m", "Remove the tracked file")
	clone()
	if _, err := os.Stat(obsolete); !os.IsNotExist(err) {
		t.Errorf("expected the upstream deletion in the working tree, got %v", err)
	}
	if data, err := os.ReadFile(notes); err != nil || string(data) != "local" {
		t.Errorf("untracked file changed: %q, %v", data, err)
	}
}
