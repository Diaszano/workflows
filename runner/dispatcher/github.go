package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Job struct {
	ID        int64
	Repo      string
	Labels    []string
	CreatedAt time.Time
}

type RunnerState int

const (
	RunnerIdle RunnerState = iota
	RunnerBusy
	RunnerGone // the job ended, or the registration was deleted
)

// RateLimited asks for no request at all before Until.
type RateLimited struct{ Until time.Time }

func (e RateLimited) Error() string {
	return "limite de uso da API do GitHub até " + e.Until.Local().Format(time.TimeOnly)
}

type Unauthorized struct{}

func (Unauthorized) Error() string { return "o GitHub recusou o token (401): confira o GH_TOKEN" }

type RepoDenied struct{ Repo, Permission string }

func (e RepoDenied) Error() string {
	return fmt.Sprintf("%s: sem acesso; o repositório existe e o token tem a permissão %s?", e.Repo, e.Permission)
}

const (
	permActions = "Actions (read)"
	permAdmin   = "Administration (read and write)"
	permVars    = "Variables (read)"
	permMeta    = "Metadata (read)"

	runnerWorkdir = "/home/runner/work"
	maxBody       = 32 << 20
)

type cachedPage struct {
	etag, next string
	body       []byte
}

// GitHub sends requests serially, as GitHub asks. Only QueuedJobs uses the cache: call it from one goroutine.
type GitHub struct {
	mu                 sync.Mutex
	base, owner, token string
	http               *http.Client
	cache              map[string]cachedPage // by path; a 304 does not count against the rate limit
}

func NewGitHub(base, owner, token string) *GitHub {
	// HTTP/1 closes a connection whose request timed out. HTTP/2 keeps it, and after the machine sleeps every
	// request would time out on the same dead connection. Requests are serial, so HTTP/2 has nothing to offer.
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment, Protocols: new(http.Protocols)}
	transport.Protocols.SetHTTP1(true)
	return &GitHub{
		base: strings.TrimSuffix(base, "/"), owner: owner, token: token,
		http:  &http.Client{Timeout: 30 * time.Second, Transport: transport},
		cache: map[string]cachedPage{},
	}
}

func (g *GitHub) repoPath(repo, format string, args ...any) string {
	return "/repos/" + url.PathEscape(g.owner) + "/" + url.PathEscape(repo) + fmt.Sprintf(format, args...)
}

// Discover lists the owner's private, active repositories whose RUNNER_LABELS asks for a self-hosted runner.
// Repositories it could not read come back joined in the error, next to the ones that worked.
func (g *GitHub) Discover(ctx context.Context) ([]string, error) {
	var repos []string
	var denied []error
	for path := "/user/repos?visibility=private&per_page=100"; path != ""; {
		var page []struct {
			Name              string
			Private, Archived bool
			Owner             struct{ Login string }
		}
		next, err := g.get(ctx, path, "", permMeta, &page)
		if err != nil {
			return nil, err
		}
		for _, r := range page {
			if !r.Private || r.Archived || !strings.EqualFold(r.Owner.Login, g.owner) {
				continue
			}
			var labels struct{ Value string }
			resp, err := g.do(ctx, "GET", g.repoPath(r.Name, "/actions/variables/RUNNER_LABELS"), "", nil)
			if err == nil && resp.status == http.StatusNotFound {
				continue // no variable: the repository uses GitHub's runners
			}
			if err == nil {
				err = resp.decode(r.Name, permVars, &labels)
			}
			if errors.As(err, new(RepoDenied)) {
				denied = append(denied, err)
				continue
			}
			if err != nil {
				return nil, err
			}
			if strings.Contains(labels.Value, "self-hosted") {
				repos = append(repos, r.Name)
			}
		}
		path = next
	}
	return repos, errors.Join(denied...)
}

func (g *GitHub) IsPrivate(ctx context.Context, repo string) (bool, error) {
	var r struct{ Private bool }
	_, err := g.get(ctx, g.repoPath(repo, ""), repo, permMeta, &r)
	return r.Private, err
}

// QueuedJobs returns every queued job. A running run is read too: its jobs with `needs` are queued later.
func (g *GitHub) QueuedJobs(ctx context.Context, repo string) ([]Job, error) {
	used := map[string]bool{}
	var runs []int64
	seen := map[int64]bool{}
	for _, status := range []string{"queued", "in_progress"} {
		for path := g.repoPath(repo, "/actions/runs?status=%s&per_page=100", status); path != ""; {
			var page struct {
				Runs []struct{ ID int64 } `json:"workflow_runs"`
			}
			next, err := g.getCached(ctx, path, repo, used, &page)
			if err != nil {
				return nil, err
			}
			for _, r := range page.Runs {
				if !seen[r.ID] {
					seen[r.ID] = true
					runs = append(runs, r.ID)
				}
			}
			path = next
		}
	}
	var jobs []Job
	for _, run := range runs {
		for path := g.repoPath(repo, "/actions/runs/%d/jobs?per_page=100", run); path != ""; {
			var page struct {
				Jobs []struct {
					ID        int64
					Status    string
					Labels    []string
					CreatedAt time.Time `json:"created_at"`
				}
			}
			next, err := g.getCached(ctx, path, repo, used, &page)
			if err != nil {
				return nil, err
			}
			for _, j := range page.Jobs {
				if j.Status == "queued" {
					jobs = append(jobs, Job{ID: j.ID, Repo: repo, Labels: j.Labels, CreatedAt: j.CreatedAt})
				}
			}
			path = next
		}
	}
	prefix := g.repoPath(repo, "/")
	maps.DeleteFunc(g.cache, func(path string, _ cachedPage) bool {
		return strings.HasPrefix(path, prefix) && !used[path]
	})
	return jobs, nil
}

func (g *GitHub) RunnerState(ctx context.Context, repo string, id int64) (RunnerState, error) {
	resp, err := g.do(ctx, "GET", g.repoPath(repo, "/actions/runners/%d", id), "", nil)
	if err != nil {
		return RunnerIdle, err
	}
	if resp.status == http.StatusNotFound {
		return RunnerGone, g.canSeeRunners(ctx, repo)
	}
	var r struct{ Busy bool }
	if err := resp.decode(repo, permAdmin, &r); err != nil {
		return RunnerIdle, err
	}
	if r.Busy {
		return RunnerBusy, nil
	}
	return RunnerIdle, nil
}

// canSeeRunners tells a runner that is gone from a repository the token lost: GitHub answers 404 to both, and
// taking the second for the first would kill a running job.
func (g *GitHub) canSeeRunners(ctx context.Context, repo string) error {
	var list struct{}
	_, err := g.get(ctx, g.repoPath(repo, "/actions/runners?per_page=1"), repo, permAdmin, &list)
	return err
}

// JIT registers a runner that takes one job. The config is a credential: it works for that runner only.
func (g *GitHub) JIT(ctx context.Context, repo, name string, labels []string) (int64, string, error) {
	resp, err := g.do(ctx, "POST", g.repoPath(repo, "/actions/runners/generate-jitconfig"), "", map[string]any{
		"name": name, "runner_group_id": 1, "labels": labels, "work_folder": runnerWorkdir,
	})
	if err != nil {
		return 0, "", err
	}
	var r struct {
		Runner struct{ ID int64 }
		Config string `json:"encoded_jit_config"`
	}
	if err := resp.decode(repo, permAdmin, &r); err != nil {
		return 0, "", err
	}
	if r.Runner.ID == 0 || r.Config == "" {
		return 0, "", errors.New("o GitHub devolveu uma configuração JIT vazia")
	}
	return r.Runner.ID, r.Config, nil
}

// DeleteRunner returns false when the runner has a job: GitHub answers 422, and that refusal is what keeps the
// dispatcher from killing a job that has just started.
func (g *GitHub) DeleteRunner(ctx context.Context, repo string, id int64) (bool, error) {
	resp, err := g.do(ctx, "DELETE", g.repoPath(repo, "/actions/runners/%d", id), "", nil)
	if err != nil {
		return false, err
	}
	switch resp.status {
	case http.StatusNoContent:
		return true, nil
	case http.StatusNotFound:
		err := g.canSeeRunners(ctx, repo)
		return err == nil, err
	case http.StatusUnprocessableEntity:
		return false, nil
	}
	return false, resp.decode(repo, permAdmin, nil)
}

type response struct {
	status     int
	etag, next string
	body       []byte
}

func (r response) decode(repo, permission string, into any) error {
	switch {
	case r.status == http.StatusForbidden || r.status == http.StatusNotFound:
		return RepoDenied{repo, permission}
	case r.status < 200 || r.status > 299:
		return fmt.Errorf("o GitHub respondeu %d", r.status)
	}
	if err := json.Unmarshal(r.body, into); err != nil {
		return fmt.Errorf("resposta inválida do GitHub: %w", err)
	}
	return nil
}

func (g *GitHub) get(ctx context.Context, path, repo, permission string, into any) (next string, err error) {
	resp, err := g.do(ctx, "GET", path, "", nil)
	if err != nil {
		return "", err
	}
	return resp.next, resp.decode(repo, permission, into)
}

func (g *GitHub) getCached(ctx context.Context, path, repo string, used map[string]bool, into any) (next string, err error) {
	used[path] = true
	old := g.cache[path]
	resp, err := g.do(ctx, "GET", path, old.etag, nil)
	if err != nil {
		return "", err
	}
	if resp.status == http.StatusNotModified {
		resp = response{status: http.StatusOK, etag: old.etag, next: old.next, body: old.body}
	}
	if err := resp.decode(repo, permActions, into); err != nil {
		return "", err
	}
	g.cache[path] = cachedPage{etag: resp.etag, next: resp.next, body: resp.body}
	return resp.next, nil
}

var nextLink = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// do sends one request. Limits and 401 come back as errors; other statuses are for the caller to judge.
func (g *GitHub) do(ctx context.Context, method, path, etag string, body any) (response, error) {
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return response{}, err
		}
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.base+path, payload)
	if err != nil {
		return response{}, err
	}
	req.Header.Set("Authorization", "Bearer "+g.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "gh-dispatcher")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	res, err := g.http.Do(req)
	if err != nil {
		return response{}, err
	}
	defer res.Body.Close()
	r := response{status: res.StatusCode, etag: res.Header.Get("ETag")}
	if r.body, err = io.ReadAll(io.LimitReader(res.Body, maxBody)); err != nil {
		return response{}, err
	}
	if r.status == http.StatusUnauthorized {
		return response{}, Unauthorized{}
	}
	if until, limited := rateLimit(res, r.body); limited {
		return response{}, RateLimited{until}
	}
	// The token goes with the request, so only follow links back to the same API
	if m := nextLink.FindStringSubmatch(res.Header.Get("Link")); m != nil {
		if rest, ok := strings.CutPrefix(m[1], g.base+"/"); ok {
			r.next = "/" + rest
		}
	}
	return r, nil
}

func rateLimit(res *http.Response, body []byte) (time.Time, bool) {
	if res.StatusCode != http.StatusForbidden && res.StatusCode != http.StatusTooManyRequests {
		return time.Time{}, false
	}
	if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil {
		return time.Now().Add(time.Duration(s) * time.Second), true
	}
	if res.Header.Get("X-RateLimit-Remaining") == "0" {
		if s, err := strconv.ParseInt(res.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
			return time.Unix(s, 0), true
		}
	}
	if res.StatusCode == http.StatusTooManyRequests || bytes.Contains(body, []byte("rate limit")) {
		return time.Now().Add(time.Minute), true
	}
	return time.Time{}, false
}
