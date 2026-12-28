//go:build docker

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestIntegration runs real pairs whose runner only sleeps. Run: go test -tags docker -run Integration ./...
func TestIntegration(t *testing.T) {
	ctx := context.Background()
	dir, _ := filepath.Abs("..")
	override := filepath.Join(t.TempDir(), "sleep.yml")
	os.WriteFile(override, []byte("services:\n  runner:\n    entrypoint: [sleep, '300']\n"), 0o600)
	cli := dockerCLI(dir)
	d := NewDocker(func(ctx context.Context, env []string, args ...string) (string, error) {
		if i := slices.Index(args, "compose.yml"); i >= 0 {
			args = slices.Insert(slices.Clone(args), i+1, "-f", override)
		}
		return cli(ctx, env, args...)
	}, dir)
	h, id, err := d.Host(ctx)
	if err != nil || id == "" {
		t.Fatal(h, id, err)
	}
	d.dir = t.TempDir() // logs only: the CLI keeps its own directory
	d.cfg, _ = LoadConfig(func(string) string { return "" }, func() (string, error) { return "x", nil }, h)
	if err := d.Build(ctx); err != nil || !strings.Contains(d.owner, ":") {
		t.Fatal(d.owner, err)
	}
	repo := "It.Test"
	t.Cleanup(func() {
		for slot := 1; slot <= 2; slot++ {
			d.compose(ctx, ProjectName(repo, slot), d.slotEnv(repo, slot), "down", "-v", "--remove-orphans")
		}
	})
	mine := func() []Pair {
		pairs, err := d.Pairs(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(pairs, func(p Pair) bool { return p.Repo != repo })
	}
	for slot := 1; slot <= 2; slot++ {
		start := time.Now()
		if err := d.Start(ctx, repo, slot, func() (int64, string, error) { return int64(slot), "x", nil }); err != nil {
			t.Fatal(err)
		}
		t.Logf("slot %d up in %v", slot, time.Since(start))
	}
	pairs := mine()
	if len(pairs) != 2 || !pairs[0].Running || !pairs[1].Running || pairs[1].Slot != 2 || pairs[1].RunnerID != 2 {
		t.Fatalf("pairs = %+v", pairs)
	}
	owner, err := cli(ctx, childEnv(), "exec", pairs[0].ContainerID, "sh", "-c", "cd /home/runner/work && touch f && id -un")
	if err != nil || strings.TrimSpace(owner) != "runner" {
		t.Errorf("workspace: %q, %v", owner, err)
	}
	for _, p := range pairs {
		if _, err := d.Finish(ctx, p); err != nil {
			t.Error(err)
		}
	}
	if left := mine(); len(left) != 0 {
		t.Errorf("left = %+v", left)
	}
	volumes, _ := cli(ctx, childEnv(), "volume", "ls", "-q")
	for _, want := range []string{"_dind-data", "_work", "-cache-amd64-mise"} {
		if !strings.Contains(volumes, ProjectName(repo, 1)+want) {
			t.Errorf("volume %s is gone", want)
		}
	}
}
