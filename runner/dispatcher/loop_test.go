package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeGitHub struct {
	mu      sync.Mutex
	repos   []string // what Discover returns
	public  map[string]bool
	jobs    map[string][]Job
	errs    map[string]error // by repo, for QueuedJobs
	state   map[int64]RunnerState
	refuse  map[int64]bool // DeleteRunner answers "busy"
	calls   []string
	nextID  int64
	jitErr  error
	discErr error
}

func (f *fakeGitHub) log(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}

func (f *fakeGitHub) count(prefix string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeGitHub) Discover(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("discover")
	return f.repos, f.discErr
}

func (f *fakeGitHub) IsPrivate(_ context.Context, repo string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("private %s", repo)
	return !f.public[repo], nil
}

func (f *fakeGitHub) QueuedJobs(_ context.Context, repo string) ([]Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("jobs %s", repo)
	return f.jobs[repo], f.errs[repo]
}

func (f *fakeGitHub) RunnerState(_ context.Context, repo string, id int64) (RunnerState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("state %s %d", repo, id)
	return f.state[id], nil
}

func (f *fakeGitHub) JIT(_ context.Context, repo, name string, _ []string) (int64, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	f.log("jit %s", repo)
	return f.nextID, "x", f.jitErr
}

func (f *fakeGitHub) DeleteRunner(_ context.Context, repo string, id int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("delete %s %d", repo, id)
	return !f.refuse[id], nil
}

type fakeHost struct {
	mu       sync.Mutex
	now      func() time.Time
	pairs    []Pair
	started  []Start
	finished []string
	hadJob   map[string]bool // by project
	hang     map[string]chan struct{}
	startErr error
	finErr   error
	exits    map[string]chan struct{} // by container
}

func (f *fakeHost) Pairs(context.Context) ([]Pair, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.pairs), nil
}

func (f *fakeHost) Start(ctx context.Context, repo string, slot int, jit func() (int64, string, error)) error {
	f.mu.Lock()
	hang := f.hang[repo]
	f.started = append(f.started, Start{repo, slot})
	f.mu.Unlock()
	if hang != nil {
		select {
		case <-hang:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	id, _, err := jit()
	if err = errors.Join(err, f.startErr); err != nil {
		return err
	}
	f.add(repo, slot, id, true)
	return nil
}

func (f *fakeHost) add(repo string, slot int, id int64, running bool) Pair {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := Pair{Repo: repo, Slot: slot, RunnerID: id, Project: ProjectName(repo, slot), ContainerID: fmt.Sprintf("c%d", id), Started: f.now(), Running: running}
	f.pairs = append(f.pairs, p)
	return p
}

// exit makes the runner in a slot stop by itself.
func (f *fakeHost) exit(repo string, slot int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.pairs {
		if p := &f.pairs[i]; p.Repo == repo && p.Slot == slot {
			p.Running, p.Finished = false, f.now()
			if ch := f.exits[p.ContainerID]; ch != nil {
				close(ch)
				delete(f.exits, p.ContainerID)
			}
		}
	}
}

func (f *fakeHost) Finish(_ context.Context, p Pair) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.finished = append(f.finished, p.Project)
	if f.finErr != nil {
		return false, f.finErr
	}
	f.pairs = slices.DeleteFunc(f.pairs, func(q Pair) bool { return q.Project == p.Project })
	return f.hadJob[p.Project], nil
}

func (f *fakeHost) Wait(ctx context.Context, id string) {
	f.mu.Lock()
	ch := make(chan struct{})
	f.exits[id] = ch
	f.mu.Unlock()
	select {
	case <-ch:
	case <-ctx.Done():
	}
}

type rig struct {
	*Loop
	t    *testing.T
	gh   *fakeGitHub
	host *fakeHost
	out  *syncBuffer
	at   time.Time
	ctx  context.Context
}

type syncBuffer struct {
	mu sync.Mutex
	bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.Buffer.Write(p)
}

func (b *syncBuffer) count(s string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Count(b.String(), s)
}

func newRig(t *testing.T, repos ...string) *rig {
	r := &rig{t: t, at: t0, out: &syncBuffer{}}
	var cancel context.CancelFunc
	r.ctx, cancel = context.WithCancel(context.Background())
	t.Cleanup(cancel)
	r.gh = &fakeGitHub{repos: repos, public: map[string]bool{}, jobs: map[string][]Job{}, errs: map[string]error{}, state: map[int64]RunnerState{}, refuse: map[int64]bool{}, nextID: 100}
	now := func() time.Time { return r.at }
	r.host = &fakeHost{now: now, hadJob: map[string]bool{}, hang: map[string]chan struct{}{}, exits: map[string]chan struct{}{}}
	cfg := cfg2
	cfg.Poll = time.Hour
	r.Loop = NewLoop(r.gh, r.host, cfg, slog.New(slog.NewTextHandler(r.out, nil)))
	r.Loop.now = now
	return r
}

// step runs one cycle and waits for everything it launched.
func (r *rig) step() {
	r.t.Helper()
	if err := r.cycle(r.ctx); err != nil {
		r.t.Fatal(err)
	}
	r.settle(0)
}

func (r *rig) settle(left int) {
	r.t.Helper()
	for r.pending > left {
		select {
		case apply := <-r.results:
			apply()
		case <-time.After(5 * time.Second):
			r.t.Fatalf("%d operations stuck", r.pending)
		}
	}
}

func (r *rig) after(d time.Duration) *rig { r.at = r.at.Add(d); return r }

func TestStartsAndFinishesAJob(t *testing.T) {
	r := newRig(t, "a")
	r.gh.jobs["a"] = []Job{job("a", 1)}
	r.step()
	if len(r.host.started) != 1 || r.host.started[0] != (Start{"a", 1}) {
		t.Fatalf("started = %v", r.host.started)
	}
	r.after(5 * time.Second).step() // idle runner already covers the job
	r.gh.jobs["a"], r.gh.state[101] = nil, RunnerBusy
	r.after(5 * time.Second).step()
	r.after(time.Hour).step()
	if len(r.host.started) != 1 || len(r.host.finished) != 0 {
		t.Fatalf("started %v, finished %v", r.host.started, r.host.finished)
	}
	r.host.hadJob["gh-a-1"] = true
	r.host.exit("a", 1)
	r.step()
	if !slices.Equal(r.host.finished, []string{"gh-a-1"}) || len(r.host.pairs) != 0 {
		t.Errorf("finished = %v, pairs = %v", r.host.finished, r.host.pairs)
	}
}

func TestFullHostDoesNotPoll(t *testing.T) {
	r := newRig(t, "a")
	r.gh.jobs["a"] = []Job{job("a", 1)}
	r.gh.state[1], r.gh.state[2] = RunnerBusy, RunnerBusy
	r.host.add("a", 1, 1, true)
	r.host.add("a", 2, 2, true)
	done := make(chan error, 1)
	go func() { done <- r.Run(r.ctx) }() // polls once an hour
	eventually(t, "both runners watched", func() bool {
		r.host.mu.Lock()
		defer r.host.mu.Unlock()
		return len(r.host.exits) == 2
	})
	if n := r.gh.count("jobs"); n != 0 {
		t.Errorf("polled the queue %d times with no free slot", n)
	}
	r.host.exit("a", 1)
	eventually(t, "a new runner right after one ends", func() bool {
		r.host.mu.Lock()
		defer r.host.mu.Unlock()
		return len(r.host.started) == 1
	})
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
	}
}

func TestSlowStartDoesNotBlock(t *testing.T) {
	r := newRig(t, "a", "b")
	r.host.hang["a"] = make(chan struct{})
	r.gh.jobs["a"], r.gh.jobs["b"] = []Job{job("a", 1), job("a", 3)}, []Job{job("b", 2)}
	r.cycle(r.ctx)
	r.settle(1)
	if len(r.host.pairs) != 1 || r.host.pairs[0].Repo != "b" {
		t.Fatalf("pairs = %+v, want b running", r.host.pairs)
	}
	r.cycle(r.ctx)
	if len(r.host.started) != 2 {
		t.Errorf("started %v: the hanging start must keep its slot", r.host.started)
	}
	close(r.host.hang["a"])
	r.settle(0)
}

func TestHalfStartedPairIsNotCleaned(t *testing.T) {
	r := newRig(t, "a")
	r.host.hang["a"] = make(chan struct{})
	r.gh.jobs["a"] = []Job{job("a", 1)}
	r.cycle(r.ctx)
	r.host.add("a", 1, 0, false) // Docker already shows the dind
	r.cycle(r.ctx)
	if len(r.host.finished) != 0 {
		t.Errorf("finished = %v", r.host.finished)
	}
	close(r.host.hang["a"])
	r.settle(0)
}

func TestAdoptsRunningPairs(t *testing.T) {
	r := newRig(t, "a")
	r.gh.jobs["a"] = []Job{job("a", 1), job("a", 2)}
	r.gh.state[1] = RunnerBusy
	r.host.add("gone-from-the-list", 1, 1, true)
	r.after(time.Hour).step()
	if len(r.host.started) != 1 || len(r.host.finished) != 0 || r.gh.count("delete") != 0 {
		t.Errorf("started %v, finished %v", r.host.started, r.host.finished)
	}
}

func TestDeadRunnersAfterDockerRestart(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("a", 1, 1, false)
	r.host.add("a", 2, 2, false)
	r.host.hadJob["gh-a-1"], r.host.hadJob["gh-a-2"] = true, true
	r.gh.jobs["a"] = []Job{job("a", 1)}
	r.step()
	r.step()
	if len(r.host.finished) != 2 || len(r.host.started) != 1 {
		t.Errorf("finished %v, started %v", r.host.finished, r.host.started)
	}
}

func TestFailedFinishIsRetriedLater(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("a", 1, 1, false)
	r.host.finErr = errors.New("docker busy")
	r.step()
	r.step()
	if len(r.host.finished) != 1 {
		t.Fatalf("finished %d times, want a pause between attempts", len(r.host.finished))
	}
	r.host.finErr = nil
	r.after(31 * time.Second).step()
	if len(r.host.pairs) != 0 {
		t.Errorf("pairs = %+v", r.host.pairs)
	}
}

func TestIdleRunnerIsRemoved(t *testing.T) {
	r := newRig(t, "a")
	r.gh.jobs["a"] = []Job{job("a", 1)}
	r.step()
	r.gh.jobs["a"] = nil // another host took it
	r.after(21 * time.Second).step()
	if r.gh.count("delete a 101") != 1 || len(r.host.pairs) != 0 {
		t.Errorf("calls %v, pairs %v", r.gh.calls, r.host.pairs)
	}
	r.gh.jobs["a"] = []Job{job("a", 2)}
	r.step()
	if len(r.host.started) != 2 {
		t.Error("removing an idle runner must not put the repository in backoff")
	}
}

func TestDeleteRefusedKeepsRunner(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("a", 1, 1, true)
	r.gh.refuse[1] = true
	r.after(time.Hour).step()
	r.step()
	if len(r.host.finished) != 0 || r.gh.count("delete") != 1 {
		t.Errorf("finished %v, calls %v", r.host.finished, r.gh.calls)
	}
}

func TestIdleRunnerStaysWhenItsQueueIsUnknown(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("a", 1, 1, true)
	r.gh.errs["a"] = errors.New("timeout")
	r.after(time.Hour).step()
	if r.gh.count("delete") != 0 {
		t.Errorf("calls %v", r.gh.calls)
	}
}

func TestIdleRunnerOfARemovedRepoIsRemoved(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("b", 1, 1, true) // b left the list
	r.after(3 * time.Minute).step()
	if len(r.host.pairs) != 0 {
		t.Errorf("pairs = %+v", r.host.pairs)
	}
}

func TestGoneButAliveRunner(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("a", 1, 1, true)
	r.gh.state[1] = RunnerGone
	r.after(time.Hour).step()
	r.after(119 * time.Second).step()
	if len(r.host.finished) != 0 {
		t.Fatal("removed too early: the runner may be uploading its log")
	}
	r.after(2 * time.Second).step()
	if len(r.host.finished) != 1 {
		t.Error("a runner GitHub forgot holds its slot forever")
	}
}

func TestForgottenBusyRunnerIsRemoved(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("a", 1, 1, true)
	r.gh.state[1] = RunnerBusy
	for range 12 {
		r.after(5 * time.Second).step()
	}
	if n := r.gh.count("state"); n > 2 {
		t.Errorf("asked about a busy runner %d times in a minute", n)
	}
	r.gh.state[1] = RunnerGone // the machine slept and GitHub gave the job up
	r.after(time.Minute).step()
	r.after(time.Minute).step()
	if len(r.host.finished) != 0 {
		t.Fatal("removed too early")
	}
	r.after(time.Minute).step()
	r.after(time.Minute).step()
	if len(r.host.finished) != 1 {
		t.Error("the dead runner holds its slot forever")
	}
}

func TestStuckJobDoesNotStarveOthers(t *testing.T) {
	r := newRig(t, "a", "b")
	r.cfg.MaxJobs = 1
	r.gh.jobs["a"], r.gh.jobs["b"] = []Job{job("a", 1)}, []Job{job("b", 2)}
	r.step()
	r.after(idleLimit + time.Second).step() // GitHub never handed a's job over
	r.step()
	if !slices.Equal(r.host.started, []Start{{"a", 1}, {"b", 1}}) {
		t.Errorf("started = %v, want a then b", r.host.started)
	}
}

func TestFastExitBacksOff(t *testing.T) {
	r := newRig(t, "a")
	r.gh.jobs["a"] = []Job{job("a", 1)}
	crash := func() { // the runner dies at once
		r.step()
		r.host.exit("a", 1)
		r.step()
	}
	for i, wait := range []time.Duration{30, 60, 120, 240, 480, 600, 600} {
		crash()
		if len(r.host.started) != i+1 {
			t.Fatalf("round %d: started %d times", i, len(r.host.started))
		}
		r.after(wait*time.Second - time.Second).step()
		if len(r.host.started) != i+1 {
			t.Fatalf("round %d: restarted before %ds", i, wait)
		}
		r.after(time.Second)
	}
	r.host.hadJob["gh-a-1"] = true
	crash()
	n := len(r.host.started)
	r.step()
	if len(r.host.started) != n+1 {
		t.Error("a job must reset the backoff")
	}
}

func TestFailedStartBacksOffAndUnregisters(t *testing.T) {
	r := newRig(t, "a", "b")
	r.host.startErr = errors.New("no image")
	r.gh.jobs["a"] = []Job{job("a", 1)}
	r.step()
	r.step()
	if len(r.host.started) != 1 || r.gh.count("delete a 101") != 1 {
		t.Errorf("started %v, calls %v", r.host.started, r.gh.calls)
	}
}

func TestRateLimitPausesPolling(t *testing.T) {
	r := newRig(t, "a")
	r.gh.errs["a"] = RateLimited{t0.Add(10 * time.Minute)}
	r.step()
	before := len(r.gh.calls)
	r.host.add("a", 1, 1, false)
	r.after(9 * time.Minute).step()
	if len(r.gh.calls) != before {
		t.Errorf("called GitHub while limited: %v", r.gh.calls[before:])
	}
	if len(r.host.finished) != 1 {
		t.Error("a finished runner must be cleaned while limited")
	}
	delete(r.gh.errs, "a")
	r.after(time.Minute + time.Second).step()
	if len(r.gh.calls) == before {
		t.Error("never resumed")
	}
}

func TestNetworkErrorsBackOff(t *testing.T) {
	r := newRig(t, "a")
	r.gh.errs["a"] = errors.New("no route")
	r.step()
	for i, wait := range []time.Duration{5, 10, 20, 40, 80, 120, 120} {
		r.after(wait*time.Second - time.Second).step()
		if n := r.gh.count("jobs"); n != i+1 {
			t.Fatalf("round %d: %d polls before %ds", i, n, wait)
		}
		r.after(time.Second).step()
		if n := r.gh.count("jobs"); n != i+2 {
			t.Fatalf("round %d: %d polls after %ds", i, n, wait)
		}
	}
}

func TestUnauthorizedStops(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("a", 1, 1, true)
	r.gh.state[1] = RunnerBusy
	r.gh.errs["a"] = Unauthorized{}
	if err := r.Run(r.ctx); !errors.As(err, new(Unauthorized)) {
		t.Errorf("Run = %v", err)
	}
	if len(r.host.pairs) != 1 {
		t.Error("busy runner removed")
	}
}

func TestDeniedRepoWarnsOnce(t *testing.T) {
	r := newRig(t, "a", "b")
	r.gh.errs["a"] = RepoDenied{"a", permActions}
	r.gh.jobs["b"] = []Job{job("b", 1)}
	r.step()
	r.step()
	if r.gh.count("jobs a") != 1 || len(r.host.started) != 1 || r.out.count("level=WARN") != 1 {
		t.Errorf("calls %v, started %v\n%s", r.gh.calls, r.host.started, r.out)
	}
	r.after(10*time.Minute + time.Second).step()
	if r.gh.count("jobs a") != 2 || r.out.count("level=WARN") != 1 {
		t.Errorf("after the next discovery: %d polls\n%s", r.gh.count("jobs a"), r.out)
	}
}

func TestPublicRepoInReposIsRefused(t *testing.T) {
	r := newRig(t)
	r.cfg.Repos = []RepoSpec{{"pub", 0}, {"a", 1}}
	r.gh.public["pub"] = true
	r.gh.jobs["pub"], r.gh.jobs["a"] = []Job{job("pub", 1)}, []Job{job("a", 2), job("a", 3)}
	r.step()
	if r.gh.count("jobs pub") != 0 || r.gh.count("discover") != 0 || r.out.count("level=ERROR") != 1 {
		t.Errorf("calls %v\n%s", r.gh.calls, r.out)
	}
	if !slices.Equal(r.host.started, []Start{{"a", 1}}) {
		t.Errorf("started %v, want a once: its max is 1", r.host.started)
	}
}

func TestShutdownKeepsBusyRunners(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("a", 1, 1, true)
	r.host.add("a", 2, 2, true)
	r.gh.state[1] = RunnerBusy
	ctx, cancel := context.WithCancel(r.ctx)
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	eventually(t, "first cycle", func() bool { return r.gh.count("jobs") > 0 })
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Run = %v", err)
	}
	if !slices.Equal(r.host.finished, []string{"gh-a-2"}) {
		t.Errorf("finished = %v, want only the idle one", r.host.finished)
	}
}

func TestShutdownUndoesAStartInProgress(t *testing.T) {
	r := newRig(t, "a")
	r.host.hang["a"] = make(chan struct{})
	r.gh.jobs["a"] = []Job{job("a", 1)}
	ctx, cancel := context.WithCancel(r.ctx)
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	eventually(t, "start", func() bool {
		r.host.mu.Lock()
		defer r.host.mu.Unlock()
		return len(r.host.started) == 1
	})
	cancel()
	if err := <-done; err != nil || len(r.host.pairs) != 0 || r.gh.count("jit") != 0 {
		t.Errorf("Run = %v, pairs %v, calls %v", err, r.host.pairs, r.gh.calls)
	}
}

func TestDeniedRepoWithALiveRunnerIsLeftAlone(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("a", 1, 1, true)
	r.gh.errs["a"] = RepoDenied{"a", permActions}
	r.step()
	before := len(r.gh.calls)
	r.after(5 * time.Minute).step()
	if len(r.gh.calls) != before {
		t.Errorf("kept calling GitHub without access: %v", r.gh.calls[before:])
	}
}

func TestLogCountsSlotsInUse(t *testing.T) {
	r := newRig(t, "a")
	r.host.add("b", 1, 1, true)
	r.gh.state[1] = RunnerBusy
	r.gh.jobs["a"] = []Job{job("a", 1)}
	r.step()
	if r.out.count(`msg="runner no ar" repo=a vaga=1 em_uso=2/2`) != 1 {
		t.Errorf("start: %s", r.out)
	}
	r.gh.jobs["a"] = nil
	r.host.hadJob["gh-b-1"] = true
	r.host.exit("b", 1)
	r.step()
	if r.out.count("em_uso=1/2") != 1 {
		t.Errorf("finish: %s", r.out)
	}
}
