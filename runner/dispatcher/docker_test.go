package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type call struct {
	env  []string
	args string
}

// fakeDocker answers a docker command by the first rule whose text is in its arguments.
type fakeDocker struct {
	calls []call
	rules []rule
}

type rule struct {
	match, out string
	err        error
	hang       bool // until the caller gives up
}

func (f *fakeDocker) exec(ctx context.Context, env []string, args ...string) (string, error) {
	c := call{env, strings.Join(args, " ")}
	f.calls = append(f.calls, c)
	for _, r := range f.rules {
		if strings.Contains(c.args, r.match) {
			if r.hang {
				<-ctx.Done()
				return "", ctx.Err()
			}
			return r.out, r.err
		}
	}
	return "", nil
}

// find returns the position of the first call that contains every text, or -1.
func (f *fakeDocker) find(texts ...string) int {
	return slices.IndexFunc(f.calls, func(c call) bool {
		return !slices.ContainsFunc(texts, func(s string) bool { return !strings.Contains(c.args, s) })
	})
}

func newTestDocker(t *testing.T, rules ...rule) (*Docker, *fakeDocker) {
	f := &fakeDocker{rules: rules}
	d := NewDocker(f.exec, t.TempDir())
	d.cfg = Config{RunnerMem: 3 * gb, DindMem: gb, Platform: "linux/amd64"}
	d.owner = "1001:121"
	d.sleep = func(context.Context, time.Duration) {}
	return d, f
}

func jitOK() (int64, string, error) { return 42, "jit-secret", nil }

func TestProjectName(t *testing.T) {
	if got := ProjectName("app", 1); got != "gh-app-1" {
		t.Errorf("app: %q", got)
	}
	valid := regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	seen := map[string]string{}
	for _, repo := range []string{"my.repo", "my-repo", "My-Repo", "My.Repo", ".github", "app"} {
		name := ProjectName(repo, 1)
		if !valid.MatchString(name) {
			t.Errorf("%s: invalid project name %q", repo, name)
		}
		if other, dup := seen[name]; dup {
			t.Errorf("%s and %s share %q", repo, other, name)
		}
		seen[name] = repo
	}
	if ProjectName("app-1", 1) == ProjectName("app", 11) {
		t.Error("app-1 slot 1 and app slot 11 share a project")
	}
}

func TestHost(t *testing.T) {
	d, _ := newTestDocker(t, rule{match: "info", out: `{"ID":"abc","NCPU":9,"MemTotal":17179869184,"Architecture":"aarch64"}`})
	h, id, err := d.Host(context.Background())
	if err != nil || id != "abc" || h.CPUs != 9 || h.MemBytes != 16*gb || h.Arch != "aarch64" {
		t.Errorf("Host = %+v, %q, %v", h, id, err)
	}
	// docker info exits 0 with empty fields when the daemon is down
	d, _ = newTestDocker(t, rule{match: "info", out: `{"ID":"","NCPU":0}`})
	if _, _, err := d.Host(context.Background()); err == nil {
		t.Error("a daemon without CPUs should be an error")
	}
}

func TestChildEnvironmentHasNoToken(t *testing.T) {
	t.Setenv("GH_TOKEN", secret)
	t.Setenv("GITHUB_TOKEN", secret)
	d, f := newTestDocker(t)
	d.cfg.Token = secret
	d.Host(context.Background())
	d.Build(context.Background())
	if err := d.Start(context.Background(), "r", 1, jitOK); err != nil {
		t.Fatal(err)
	}
	d.Pairs(context.Background())
	d.Finish(context.Background(), Pair{Repo: "r", Slot: 1, Project: "gh-r-1", ContainerID: "c"})
	for _, c := range f.calls {
		if strings.Contains(c.args, secret) || strings.Contains(strings.Join(c.env, " "), secret) {
			t.Errorf("the token reached: docker %s", c.args)
		}
		if !slices.ContainsFunc(c.env, func(s string) bool { return strings.HasPrefix(s, "PATH=") }) {
			t.Errorf("no PATH for: docker %s", c.args)
		}
	}
}

func TestJITOnlyInEnvironment(t *testing.T) {
	d, f := newTestDocker(t, rule{match: "up -d --no-deps", err: errors.New("bad: jit-secret")})
	err := d.Start(context.Background(), "r", 1, jitOK)
	if err == nil || strings.Contains(err.Error(), "jit-secret") {
		t.Errorf("err = %v, want one without the JIT config", err)
	}
	for i, c := range f.calls {
		has := slices.Contains(c.env, "RUNNER_JIT=jit-secret")
		if starts := i == f.find("up -d --no-deps"); has != starts || strings.Contains(c.args, "jit-secret") {
			t.Errorf("JIT in env = %v for: docker %s", has, c.args)
		}
	}
}

func TestStartOrder(t *testing.T) {
	d, f := newTestDocker(t)
	at := -1
	err := d.Start(context.Background(), "r", 2, func() (int64, string, error) { at = len(f.calls); return jitOK() })
	if err != nil {
		t.Fatal(err)
	}
	up, ready, wipe, run := f.find("up -d", "dind"), f.find("exec -T dind docker info"), f.find("docker rm -f", "chown 1001:121"), f.find("up -d --no-deps", "runner")
	if !(0 <= up && up < ready && ready < wipe && wipe < at && at <= run) {
		t.Errorf("order: up %d, ready %d, wipe %d, jit %d, runner %d", up, ready, wipe, at, run)
	}
	env := f.calls[run].env
	for _, want := range []string{"DISPATCHER_REPO=r", "DISPATCHER_SLOT=2", "DISPATCHER_RUNNER_ID=42", "CACHE_VOLUME=gh-r-2-cache-amd64",
		fmt.Sprintf("RUNNER_MEMORY=%d", 3*gb), fmt.Sprintf("DIND_MEMORY=%d", gb), "RUNNER_PLATFORM=linux/amd64"} {
		if !slices.Contains(env, want) {
			t.Errorf("the runner starts without %s", want)
		}
	}
	if !strings.Contains(f.calls[run].args, "-p gh-r-2 ") {
		t.Errorf("args = %s", f.calls[run].args)
	}
}

func TestStartFailureLeavesNothing(t *testing.T) {
	d, f := newTestDocker(t, rule{match: "exec -T dind docker info", err: errors.New("no daemon")})
	asked := false
	err := d.Start(context.Background(), "r", 1, func() (int64, string, error) { asked = true; return jitOK() })
	if err == nil || asked || f.find("down") < 0 {
		t.Errorf("dead dind: err %v, JIT asked %v, removed %v", err, asked, f.find("down") >= 0)
	}
	d, f = newTestDocker(t)
	if err := d.Start(context.Background(), "r", 1, func() (int64, string, error) { return 0, "", errors.New("no jit") }); err == nil || f.find("down") < 0 || f.find("--no-deps") >= 0 {
		t.Errorf("failed JIT: err %v, calls %+v", err, f.calls)
	}
}

func inspect(project, service, repo, slot, id string, running bool) string {
	return fmt.Sprintf(`{"Id":"%s-%s","State":{"Running":%v,"OOMKilled":false,"StartedAt":"2026-01-01T00:00:10Z","FinishedAt":"2026-01-01T00:05:00Z"},
	"Config":{"Labels":{"com.docker.compose.project":%q,"com.docker.compose.service":%q,"dispatcher.repo":%q,"dispatcher.slot":%q,"dispatcher.runner-id":%q}}}`,
		project, service, running, project, service, repo, slot, id)
}

func TestPairs(t *testing.T) {
	list := "[" + strings.Join([]string{
		inspect("gh-a-1", "dind", "a", "1", "", true), inspect("gh-a-1", "runner", "a", "1", "7", true),
		inspect("gh-b-3", "dind", "b", "3", "", true),                                                    // crashed while starting
		inspect("gh-c-1", "dind", "c", "1", "", false), inspect("gh-c-1", "runner", "c", "1", "9", true), // lost its network
		inspect("x", "dind", "", "", "", true), // a manual compose up
	}, ",") + "]"
	d, _ := newTestDocker(t, rule{match: "ps -aq", out: "1\n2\n"}, rule{match: "inspect", out: list})
	pairs, err := d.Pairs(context.Background())
	if err != nil || len(pairs) != 3 {
		t.Fatalf("pairs = %+v, err = %v", pairs, err)
	}
	a, b, c := pairs[0], pairs[1], pairs[2]
	if a.Repo != "a" || a.Slot != 1 || a.RunnerID != 7 || !a.Running || a.ContainerID != "gh-a-1-runner" || a.Started.IsZero() {
		t.Errorf("a = %+v", a)
	}
	if b.Running || b.Slot != 3 || b.ContainerID != "" {
		t.Errorf("b = %+v, want not running", b)
	}
	if c.Running {
		t.Errorf("c = %+v, want not running without its dind", c)
	}
}

func TestPairsErrorIsNotEmpty(t *testing.T) {
	d, _ := newTestDocker(t, rule{match: "ps -aq", err: errors.New("daemon down")})
	if _, err := d.Pairs(context.Background()); err == nil {
		t.Error("a failed listing must not look like an idle host")
	}
	d, f := newTestDocker(t, rule{match: "ps -aq", out: ""})
	if pairs, err := d.Pairs(context.Background()); err != nil || len(pairs) != 0 || f.find("inspect") >= 0 {
		t.Errorf("no containers: %v, %v", pairs, err)
	}
}

func TestFinishKeepsVolumes(t *testing.T) {
	d, f := newTestDocker(t, rule{match: "logs c1", out: "Running job: build\n"})
	hadJob, err := d.Finish(context.Background(), Pair{Repo: "r", Slot: 1, RunnerID: 42, Project: "gh-r-1", ContainerID: "c1"})
	if err != nil || !hadJob {
		t.Errorf("hadJob = %v, err = %v", hadJob, err)
	}
	down := f.find("down")
	if down < 0 || strings.Contains(f.calls[down].args+" ", " -v ") || strings.Contains(f.calls[down].args, "--volumes") {
		t.Errorf("down = %d %+v", down, f.calls)
	}
	if f.find("volume rm") >= 0 || f.find("logs c1") > down {
		t.Errorf("calls = %+v", f.calls)
	}
	files, _ := filepath.Glob(filepath.Join(d.dir, "logs", "r-*-42.log"))
	if len(files) != 1 {
		t.Fatalf("log files = %v", files)
	}
	if b, _ := os.ReadFile(files[0]); string(b) != "Running job: build\n" {
		t.Errorf("log = %q", b)
	}
}

func TestFinishWithoutRunner(t *testing.T) {
	d, f := newTestDocker(t)
	if hadJob, err := d.Finish(context.Background(), Pair{Repo: "r", Slot: 1, Project: "gh-r-1"}); hadJob || err != nil || f.find("down") < 0 || f.find("logs") >= 0 {
		t.Errorf("hadJob = %v, err = %v, calls = %+v", hadJob, err, f.calls)
	}
}

func TestFinishReportsFailedRemoval(t *testing.T) {
	d, _ := newTestDocker(t, rule{match: "down", err: errors.New("busy")})
	if _, err := d.Finish(context.Background(), Pair{Repo: "r", Slot: 1, Project: "gh-r-1", ContainerID: "c"}); err == nil {
		t.Error("the slot is still taken: want an error")
	}
}

func TestHungDindFreesTheSlot(t *testing.T) {
	for _, hung := range []string{"exec -T dind", "logs c"} {
		synctest.Test(t, func(t *testing.T) {
			d, f := newTestDocker(t, rule{match: hung, hang: true})
			if _, err := d.Finish(context.Background(), Pair{Repo: "r", Slot: 1, Project: "gh-r-1", ContainerID: "c"}); err != nil || f.find("down") < 0 {
				t.Errorf("%s: err = %v, down at %d", hung, err, f.find("down"))
			}
		})
	}
}

func TestHungDockerIsAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, hung := range []string{"up -d dind", "docker info", "rm -f", "up -d --no-deps"} {
			d, _ := newTestDocker(t, rule{match: hung, hang: true})
			if err := d.Start(context.Background(), "r", 1, jitOK); err == nil {
				t.Errorf("Start with a hung %q: no error", hung)
			}
		}
		d, _ := newTestDocker(t, rule{match: "ps -aq", hang: true})
		if _, err := d.Pairs(context.Background()); err == nil {
			t.Error("Pairs: no error")
		}
		d, _ = newTestDocker(t, rule{match: "down", hang: true})
		if _, err := d.Finish(context.Background(), Pair{Repo: "r", Slot: 1, Project: "gh-r-1"}); err == nil {
			t.Error("Finish: no error")
		}
	})
}

// The runner may be up, with a job, even when the command that started it fails.
func TestFailureAfterRegisteringKeepsThePair(t *testing.T) {
	d, f := newTestDocker(t, rule{match: "up -d --no-deps", err: errors.New("lost connection")})
	if err := d.Start(context.Background(), "r", 1, jitOK); err == nil || f.find("down") >= 0 {
		t.Errorf("err = %v, down at %d", err, f.find("down"))
	}
}

func TestRetriedFinishKeepsOneLog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d, _ := newTestDocker(t, rule{match: "down", err: errors.New("busy")})
		for range 3 {
			d.Finish(context.Background(), Pair{Repo: "r", Slot: 1, RunnerID: 42, Project: "gh-r-1", ContainerID: "c"})
			time.Sleep(30 * time.Second)
		}
		if files, _ := filepath.Glob(filepath.Join(d.dir, "logs", "*.log")); len(files) != 1 {
			t.Errorf("logs = %v, want 1", files)
		}
	})
}

func TestTimeoutKillsDockerChildren(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\nsleep 20 &\nwait\n"), 0o700)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := dockerCLI(dir)(ctx, os.Environ(), "compose"); err == nil || time.Since(start) > 3*time.Second {
		t.Errorf("err = %v after %v: a plugin outlived docker", err, time.Since(start))
	}
}

func TestFinishDropsHugeImageCache(t *testing.T) {
	df := func(images, cache string) string {
		return fmt.Sprintf("{\"Type\":\"Images\",\"Size\":%q}\n{\"Type\":\"Containers\",\"Size\":\"90GB\"}\n{\"Type\":\"Build Cache\",\"Size\":%q}\n", images, cache)
	}
	for out, want := range map[string]bool{df("15.5GB", "4.6GB"): true, df("15.5GB", "400MB"): false, df("1.2TB", "0B"): true, "junk": false} {
		d, f := newTestDocker(t, rule{match: "system df", out: out})
		d.Finish(context.Background(), Pair{Repo: "r", Slot: 1, Project: "gh-r-1", ContainerID: "c"})
		if i := f.find("volume rm gh-r-1_dind-data"); (i > f.find("down")) != want {
			t.Errorf("%q: volume removed at %d, want removed after down = %v", out, i, want)
		}
	}
}

func TestLogsKeepNewest50(t *testing.T) {
	d, _ := newTestDocker(t)
	dir := filepath.Join(d.dir, "logs")
	os.MkdirAll(dir, 0o700)
	for i := range 55 {
		name := filepath.Join(dir, fmt.Sprintf("r-%02d.log", i))
		os.WriteFile(name, nil, 0o600)
		at := time.Now().Add(time.Duration(i-100) * time.Minute)
		os.Chtimes(name, at, at)
	}
	d.Finish(context.Background(), Pair{Repo: "r", Slot: 1, Project: "gh-r-1", ContainerID: "c"})
	files, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	if len(files) != 50 || slices.Contains(files, filepath.Join(dir, "r-05.log")) || !slices.Contains(files, filepath.Join(dir, "r-06.log")) {
		t.Errorf("%d files left: %v", len(files), files)
	}
}
