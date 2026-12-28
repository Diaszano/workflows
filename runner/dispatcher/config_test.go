package main

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const gb = int64(1) << 30

var mac = Host{CPUs: 9, MemBytes: 16 * gb, Arch: "aarch64"}

func envOf(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func ghToken() (string, error) { return "gho_from_gh", nil }

func load(t *testing.T, h Host, kv map[string]string) Config {
	t.Helper()
	c, err := LoadConfig(envOf(kv), ghToken, h)
	if err != nil {
		t.Fatalf("LoadConfig(%v): %v", kv, err)
	}
	return c
}

func TestDefaultsOn16GBMac(t *testing.T) {
	c := load(t, mac, nil)
	if c.MaxJobs != 2 {
		t.Errorf("MaxJobs = %d, want 2", c.MaxJobs)
	}
	if c.Poll != 5*time.Second {
		t.Errorf("Poll = %v, want 5s", c.Poll)
	}
	if want := []string{"self-hosted", "Linux", "X64", "docker"}; !reflect.DeepEqual(c.Labels, want) {
		t.Errorf("Labels = %v, want %v", c.Labels, want)
	}
	if c.Owner != "Diaszano" || c.Platform != "linux/amd64" || len(c.Repos) != 0 || len(c.Warnings) != 0 {
		t.Errorf("unexpected defaults: %+v", c)
	}
}

func TestMemoryNeverOvercommits(t *testing.T) {
	for _, mem := range []int64{4 * gb, 8 * gb, 16 * gb, 64 * gb} {
		usable := mem - max(mem/10, gb)
		for _, jobs := range []string{"1", "2", "3", "4", "5", "6", "7", "8"} {
			c := load(t, Host{CPUs: 8, MemBytes: mem}, map[string]string{"MAX_JOBS": jobs})
			if total := int64(c.MaxJobs) * (c.RunnerMem + c.DindMem); total > usable || total < usable*99/100 {
				t.Errorf("mem %d, %s jobs: limits add up to %d of %d usable", mem, jobs, total, usable)
			}
			if ratio := float64(c.RunnerMem) / float64(c.RunnerMem+c.DindMem); ratio < 0.749 || ratio > 0.751 {
				t.Errorf("mem %d, %s jobs: runner share = %.3f, want 0.75", mem, jobs, ratio)
			}
		}
	}
}

func TestTinyHostStillRunsOneJob(t *testing.T) {
	if c := load(t, Host{CPUs: 2, MemBytes: 4 * gb}, nil); c.MaxJobs != 1 {
		t.Errorf("MaxJobs = %d, want 1", c.MaxJobs)
	}
}

func TestReposSyntax(t *testing.T) {
	c := load(t, mac, map[string]string{"REPOS": " a  b:2 "})
	if want := []RepoSpec{{"a", 0}, {"b", 2}}; !reflect.DeepEqual(c.Repos, want) {
		t.Errorf("Repos = %v, want %v", c.Repos, want)
	}
	for _, bad := range []string{"a:0", "a:x", "a a", "a A", ":2", "owner/a"} {
		if _, err := LoadConfig(envOf(map[string]string{"REPOS": bad}), ghToken, mac); err == nil || !strings.Contains(err.Error(), "REPOS") {
			t.Errorf("REPOS=%q: err = %v, want one naming REPOS", bad, err)
		}
	}
}

func TestBadValueNamesTheVariable(t *testing.T) {
	for _, kv := range [][2]string{
		{"MAX_JOBS", "dois"}, {"MAX_JOBS", "0"}, {"POLL_INTERVAL", "1s"}, {"POLL_INTERVAL", "5"},
		{"RUNNER_MEMORY", "muito"}, {"DIND_MEMORY", "-1g"}, {"RUNNER_PLATFORM", "windows"},
	} {
		if _, err := LoadConfig(envOf(map[string]string{kv[0]: kv[1]}), ghToken, mac); err == nil || !strings.Contains(err.Error(), kv[0]) {
			t.Errorf("%s=%s: err = %v, want one naming the variable", kv[0], kv[1], err)
		}
	}
}

func TestOverridesWarnWhenOvercommitted(t *testing.T) {
	c := load(t, mac, map[string]string{"RUNNER_MEMORY": "10g", "MAX_JOBS": "2"})
	if c.RunnerMem != 10*gb {
		t.Errorf("RunnerMem = %d, want 10g", c.RunnerMem)
	}
	if len(c.Warnings) != 1 {
		t.Errorf("Warnings = %q, want one", c.Warnings)
	}
	if c := load(t, mac, map[string]string{"RUNNER_MEMORY": "512m"}); c.RunnerMem != 512<<20 || len(c.Warnings) != 0 {
		t.Errorf("512m: %d, warnings %q", c.RunnerMem, c.Warnings)
	}
}

func TestReplicasIsIgnoredWithWarning(t *testing.T) {
	c := load(t, mac, map[string]string{"REPLICAS": "4"})
	if c.MaxJobs != 2 || len(c.Warnings) != 1 || !strings.Contains(c.Warnings[0], "REPLICAS") {
		t.Errorf("MaxJobs = %d, Warnings = %q", c.MaxJobs, c.Warnings)
	}
}

func TestKVMAndArm(t *testing.T) {
	kvm := mac
	kvm.KVM = true
	if c := load(t, kvm, map[string]string{"LABELS": "docker, casa"}); !reflect.DeepEqual(c.Labels, []string{"self-hosted", "Linux", "X64", "docker", "casa", "kvm"}) {
		t.Errorf("Labels = %v", c.Labels)
	}
	if c := load(t, mac, map[string]string{"RUNNER_PLATFORM": "linux/arm64"}); !slices.Contains(c.Labels, "ARM64") || slices.Contains(c.Labels, "X64") {
		t.Errorf("Labels = %v, want ARM64 and not X64", c.Labels)
	}
}

func TestTokenFallsBackToGh(t *testing.T) {
	if c := load(t, mac, nil); c.Token != "gho_from_gh" {
		t.Errorf("Token not taken from gh")
	}
	if c := load(t, mac, map[string]string{"GH_TOKEN": "from_env"}); c.Token != "from_env" {
		t.Errorf("GH_TOKEN ignored")
	}
	none := func() (string, error) { return "", errors.New("not logged in") }
	if _, err := LoadConfig(envOf(nil), none, mac); err == nil || !strings.Contains(err.Error(), "GH_TOKEN") {
		t.Errorf("err = %v, want one naming GH_TOKEN", err)
	}
}
