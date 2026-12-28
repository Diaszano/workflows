package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const secret = "ghp_very_secret"

// fakeAPI answers by "METHOD path?query" and sends an ETag made from the body.
type fakeAPI struct {
	*httptest.Server
	t         *testing.T
	responses map[string]func(http.ResponseWriter, *http.Request)
	requests  []string
	hits304   int
}

func newFakeAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{t: t, responses: map[string]func(http.ResponseWriter, *http.Request){}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.RequestURI()
		f.requests = append(f.requests, key)
		if got := r.Header.Get("Authorization"); got != "Bearer "+secret {
			t.Errorf("%s: Authorization = %q", key, got)
		}
		if h := f.responses[key]; h != nil {
			h(w, r)
			return
		}
		w.WriteHeader(404)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeAPI) client() *GitHub { return NewGitHub(f.URL, "o", secret) }

func (f *fakeAPI) json(key, body string) { f.page(key, body, "") }

func (f *fakeAPI) page(key, body, next string) {
	f.responses[key] = func(w http.ResponseWriter, r *http.Request) {
		etag := fmt.Sprintf(`W/"%x"`, len(body))
		if next != "" {
			w.Header().Set("Link", fmt.Sprintf(`<%s%s>; rel="next", <%s/x>; rel="last"`, f.URL, next, f.URL))
		}
		w.Header().Set("ETag", etag)
		if r.Header.Get("If-None-Match") == etag {
			f.hits304++
			w.WriteHeader(304)
			return
		}
		fmt.Fprint(w, body)
	}
}

func (f *fakeAPI) status(key string, code int, header map[string]string, body string) {
	f.responses[key] = func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(code)
		fmt.Fprint(w, body)
	}
}

const (
	queuedRuns  = "GET /repos/o/r/actions/runs?status=queued&per_page=100"
	runningRuns = "GET /repos/o/r/actions/runs?status=in_progress&per_page=100"
)

func jobsOf(run int) string {
	return fmt.Sprintf("GET /repos/o/r/actions/runs/%d/jobs?per_page=100", run)
}

func ids(jobs []Job) []int64 {
	var out []int64
	for _, j := range jobs {
		out = append(out, j.ID)
	}
	return out
}

func TestQueuedJobsInQueuedAndRunningRuns(t *testing.T) {
	f := newFakeAPI(t)
	f.json(queuedRuns, `{"workflow_runs":[{"id":1}]}`)
	f.json(runningRuns, `{"workflow_runs":[{"id":2}]}`)
	f.json(jobsOf(1), `{"jobs":[{"id":10,"status":"queued","labels":["self-hosted","docker"],"created_at":"2026-01-02T03:04:05Z"}]}`)
	f.json(jobsOf(2), `{"jobs":[{"id":20,"status":"in_progress","labels":["self-hosted"]},{"id":21,"status":"queued","labels":["self-hosted"]},{"id":22,"status":"completed"}]}`)
	jobs, err := f.client().QueuedJobs(context.Background(), "r")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids(jobs), []int64{10, 21}) {
		t.Fatalf("jobs = %v, want 10 and 21", ids(jobs))
	}
	j := jobs[0]
	if j.Repo != "r" || !slices.Equal(j.Labels, []string{"self-hosted", "docker"}) || !j.CreatedAt.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("job = %+v", j)
	}
}

func TestRunInBothListsIsReadOnce(t *testing.T) {
	f := newFakeAPI(t)
	f.json(queuedRuns, `{"workflow_runs":[{"id":1}]}`)
	f.json(runningRuns, `{"workflow_runs":[{"id":1}]}`)
	f.json(jobsOf(1), `{"jobs":[{"id":10,"status":"queued"}]}`)
	if jobs, err := f.client().QueuedJobs(context.Background(), "r"); err != nil || len(jobs) != 1 {
		t.Errorf("jobs = %v, err = %v, want job 10 once", ids(jobs), err)
	}
}

func TestSecondCallSendsETagAndReuses304(t *testing.T) {
	f := newFakeAPI(t)
	f.json(queuedRuns, `{"workflow_runs":[{"id":1}]}`)
	f.json(runningRuns, `{"workflow_runs":[]}`)
	f.json(jobsOf(1), `{"jobs":[{"id":10,"status":"queued"}]}`)
	g := f.client()
	first, _ := g.QueuedJobs(context.Background(), "r")
	second, err := g.QueuedJobs(context.Background(), "r")
	if err != nil || !slices.Equal(ids(first), ids(second)) || len(second) != 1 {
		t.Errorf("second = %v, err = %v", ids(second), err)
	}
	if f.hits304 != 3 {
		t.Errorf("304 responses = %d, want 3", f.hits304)
	}
	// The run ends: its cached page goes away
	f.json(queuedRuns, `{"workflow_runs":[],"x":0}`)
	if jobs, err := g.QueuedJobs(context.Background(), "r"); err != nil || len(jobs) != 0 {
		t.Errorf("after the run ended: %v, %v", ids(jobs), err)
	}
	if len(g.cache) != 2 {
		t.Errorf("cache has %d entries, want the 2 run lists", len(g.cache))
	}
}

func TestJobsBeyondFirstPage(t *testing.T) {
	page := func(from, to int) string {
		var jobs []map[string]any
		for i := from; i <= to; i++ {
			jobs = append(jobs, map[string]any{"id": i, "status": "queued"})
		}
		b, _ := json.Marshal(map[string]any{"jobs": jobs})
		return string(b)
	}
	f := newFakeAPI(t)
	f.json(queuedRuns, `{"workflow_runs":[{"id":1}]}`)
	f.json(runningRuns, `{"workflow_runs":[]}`)
	f.page(jobsOf(1), page(1, 100), "/repos/o/r/actions/runs/1/jobs?per_page=100&page=2")
	f.json(jobsOf(1)+"&page=2", page(101, 150))
	g := f.client()
	for range 2 { // the second time every page is a 304
		if jobs, err := g.QueuedJobs(context.Background(), "r"); err != nil || len(jobs) != 150 {
			t.Fatalf("got %d jobs, err %v, want 150", len(jobs), err)
		}
	}
}

func TestDiscoverFilters(t *testing.T) {
	f := newFakeAPI(t)
	repo := func(name, owner string, private, archived bool) string {
		return fmt.Sprintf(`{"name":%q,"private":%v,"archived":%v,"owner":{"login":%q}}`, name, private, archived, owner)
	}
	f.json("GET /user/repos?visibility=private&per_page=100", "["+strings.Join([]string{
		repo("yes", "O", true, false), repo("public", "o", false, false), repo("old", "o", true, true),
		repo("novar", "o", true, false), repo("hosted", "o", true, false), repo("other", "someone", true, false), repo("denied", "o", true, false),
	}, ",")+"]")
	for _, name := range []string{"yes", "public", "old", "other"} {
		f.json("GET /repos/o/"+name+"/actions/variables/RUNNER_LABELS", `{"value":"[\"self-hosted\",\"docker\"]"}`)
	}
	f.json("GET /repos/o/hosted/actions/variables/RUNNER_LABELS", `{"value":"[\"ubuntu-latest\"]"}`)
	f.status("GET /repos/o/denied/actions/variables/RUNNER_LABELS", 403, nil, `{"message":"Resource not accessible by personal access token"}`)
	repos, err := f.client().Discover(context.Background())
	if !slices.Equal(repos, []string{"yes"}) {
		t.Errorf("repos = %v, want [yes]", repos)
	}
	var denied RepoDenied
	if !errors.As(err, &denied) || denied.Repo != "denied" || !strings.Contains(denied.Permission, "Variables") {
		t.Errorf("err = %v, want the denied repository reported", err)
	}
}

func TestIsPrivate(t *testing.T) {
	f := newFakeAPI(t)
	f.json("GET /repos/o/a", `{"private":true}`)
	f.json("GET /repos/o/b", `{"private":false}`)
	if ok, err := f.client().IsPrivate(context.Background(), "a"); !ok || err != nil {
		t.Errorf("a: %v %v", ok, err)
	}
	if ok, err := f.client().IsPrivate(context.Background(), "b"); ok || err != nil {
		t.Errorf("b: %v %v", ok, err)
	}
	if ok, err := f.client().IsPrivate(context.Background(), "missing"); ok || !errors.As(err, new(RepoDenied)) {
		t.Errorf("missing: %v %v, want RepoDenied", ok, err)
	}
}

func TestRunnerState(t *testing.T) {
	f := newFakeAPI(t)
	f.json("GET /repos/o/r/actions/runners/1", `{"busy":false}`)
	f.json("GET /repos/o/r/actions/runners/2", `{"busy":true}`)
	f.json(runnerList, `{"runners":[]}`)
	for id, want := range map[int64]RunnerState{1: RunnerIdle, 2: RunnerBusy, 3: RunnerGone} {
		if got, err := f.client().RunnerState(context.Background(), "r", id); got != want || err != nil {
			t.Errorf("runner %d: %v, %v, want %v", id, got, err, want)
		}
	}
}

const runnerList = "GET /repos/o/r/actions/runners?per_page=1"

// GitHub also answers 404 when the token cannot see the repository: that says nothing about the runner.
func TestLostAccessIsNotAGoneRunner(t *testing.T) {
	g := newFakeAPI(t).client() // 404 for everything
	if state, err := g.RunnerState(context.Background(), "r", 1); !errors.As(err, new(RepoDenied)) {
		t.Errorf("RunnerState = %v, %v, want RepoDenied", state, err)
	}
	if deleted, err := g.DeleteRunner(context.Background(), "r", 1); deleted || !errors.As(err, new(RepoDenied)) {
		t.Errorf("DeleteRunner = %v, %v, want RepoDenied", deleted, err)
	}
}

// deadAfterFirst forwards to addr. Once silent, connections already open stop carrying data, as after a sleep.
func deadAfterFirst(t *testing.T, addr string) (proxy string, silence func()) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	var mu sync.Mutex
	var open []*atomic.Bool
	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}
			out, err := net.Dial("tcp", addr)
			if err != nil {
				in.Close()
				continue
			}
			t.Cleanup(func() { in.Close(); out.Close() })
			dead := &atomic.Bool{}
			mu.Lock()
			open = append(open, dead)
			mu.Unlock()
			for _, c := range [][2]net.Conn{{in, out}, {out, in}} {
				go func() {
					buf := make([]byte, 32<<10)
					for {
						n, err := c[0].Read(buf)
						if err != nil {
							return
						}
						if !dead.Load() {
							c[1].Write(buf[:n])
						}
					}
				}()
			}
		}
	}()
	return l.Addr().String(), func() {
		mu.Lock()
		defer mu.Unlock()
		for _, dead := range open {
			dead.Store(true)
		}
	}
}

func TestDeadConnectionIsNotReused(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"private":true}`) }))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	proxy, silence := deadAfterFirst(t, srv.Listener.Addr().String())
	g := NewGitHub("https://"+proxy, "o", secret)
	tr := g.http.Transport.(*http.Transport)
	tr.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	tr.ForceAttemptHTTP2 = true // a custom TLS config alone would turn HTTP/2 off and hide the problem
	if _, err := g.IsPrivate(context.Background(), "r"); err != nil {
		t.Fatal(err)
	}
	silence()
	g.http.Timeout = 300 * time.Millisecond
	if _, err := g.IsPrivate(context.Background(), "r"); err == nil {
		t.Fatal("the dead connection answered")
	}
	g.http.Timeout = 5 * time.Second
	if _, err := g.IsPrivate(context.Background(), "r"); err != nil {
		t.Errorf("still on the dead connection: %v", err)
	}
}

func TestJITBody(t *testing.T) {
	f := newFakeAPI(t)
	var body map[string]any
	f.responses["POST /repos/o/r/actions/runners/generate-jitconfig"] = func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(201)
		fmt.Fprint(w, `{"runner":{"id":42},"encoded_jit_config":"abc"}`)
	}
	id, config, err := f.client().JIT(context.Background(), "r", "n1", []string{"self-hosted", "docker"})
	if id != 42 || config != "abc" || err != nil {
		t.Errorf("JIT = %d, %q, %v", id, config, err)
	}
	if fmt.Sprint(body) != fmt.Sprint(map[string]any{"name": "n1", "runner_group_id": 1, "labels": []string{"self-hosted", "docker"}, "work_folder": "/home/runner/work"}) {
		t.Errorf("body = %v", body)
	}
}

func TestDeleteBusyRunner(t *testing.T) {
	f := newFakeAPI(t)
	f.status("DELETE /repos/o/r/actions/runners/1", 422, nil, `{"message":"Runner x is currently running a job and cannot be deleted."}`)
	f.status("DELETE /repos/o/r/actions/runners/2", 204, nil, "")
	f.status("DELETE /repos/o/r/actions/runners/4", 500, nil, "")
	f.json(runnerList, `{"runners":[]}`)
	for id, want := range map[int64]bool{1: false, 2: true, 3: true} {
		if got, err := f.client().DeleteRunner(context.Background(), "r", id); got != want || err != nil {
			t.Errorf("runner %d: %v, %v, want %v", id, got, err, want)
		}
	}
	if deleted, err := f.client().DeleteRunner(context.Background(), "r", 4); deleted || err == nil {
		t.Errorf("500: %v, %v, want an error", deleted, err)
	}
}

func TestRateLimit(t *testing.T) {
	reset := time.Now().Add(20 * time.Minute).Truncate(time.Second)
	for name, c := range map[string]struct {
		code   int
		header map[string]string
		body   string
		want   time.Duration
	}{
		"retry-after": {403, map[string]string{"Retry-After": "7"}, "", 7 * time.Second},
		"remaining 0": {403, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": fmt.Sprint(reset.Unix())}, "", time.Until(reset)},
		"bare 429":    {429, nil, "", time.Minute},
		"secondary":   {403, nil, `{"message":"You have exceeded a secondary rate limit"}`, time.Minute},
	} {
		f := newFakeAPI(t)
		f.status(queuedRuns, c.code, c.header, c.body)
		_, err := f.client().QueuedJobs(context.Background(), "r")
		var limited RateLimited
		if !errors.As(err, &limited) {
			t.Errorf("%s: err = %v, want RateLimited", name, err)
			continue
		}
		if d := time.Until(limited.Until) - c.want; d.Abs() > 2*time.Second {
			t.Errorf("%s: off by %v", name, d)
		}
	}
}

func TestDeniedAndUnauthorized(t *testing.T) {
	f := newFakeAPI(t)
	f.status(queuedRuns, 403, nil, `{"message":"Resource not accessible"}`)
	_, err := f.client().QueuedJobs(context.Background(), "r")
	var denied RepoDenied
	if !errors.As(err, &denied) || denied.Repo != "r" || !strings.Contains(denied.Permission, "Actions") {
		t.Errorf("403: %v", err)
	}
	f.status(queuedRuns, 401, nil, "")
	if _, err := f.client().QueuedJobs(context.Background(), "r"); !errors.As(err, new(Unauthorized)) {
		t.Errorf("401: %v", err)
	}
}

func TestErrorsNeverContainToken(t *testing.T) {
	f := newFakeAPI(t)
	g := f.client()
	for _, code := range []int{401, 403, 500} {
		f.status(queuedRuns, code, nil, secret)
		if _, err := g.QueuedJobs(context.Background(), "r"); err == nil || strings.Contains(err.Error(), secret) {
			t.Errorf("%d: err = %v", code, err)
		}
	}
	f.Close()
	if _, err := g.QueuedJobs(context.Background(), "r"); err == nil || strings.Contains(err.Error(), secret) {
		t.Errorf("closed: err = %v", err)
	}
}

func TestHungServerTimesOut(t *testing.T) {
	f := newFakeAPI(t)
	f.responses[queuedRuns] = func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
	g := f.client()
	if g.http.Timeout != 30*time.Second {
		t.Errorf("default timeout = %v, want 30s", g.http.Timeout)
	}
	g.http.Timeout = 50 * time.Millisecond
	start := time.Now()
	if _, err := g.QueuedJobs(context.Background(), "r"); err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("err = %v after %v", err, time.Since(start))
	}
}
