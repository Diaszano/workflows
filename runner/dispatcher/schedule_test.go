package main

import (
	"reflect"
	"testing"
	"time"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

var cfg2 = Config{MaxJobs: 2, Labels: []string{"self-hosted", "Linux", "X64", "docker"}}

func job(repo string, minute int, labels ...string) Job {
	if labels == nil {
		labels = []string{"self-hosted", "docker"}
	}
	return Job{ID: int64(minute), Repo: repo, Labels: labels, CreatedAt: t0.Add(time.Duration(minute) * time.Minute)}
}

func busy(repo string, slot int) Live {
	return Live{Pair: Pair{Repo: repo, Slot: slot, Running: true, Started: t0}}
}

func idle(repo string, slot int) Live {
	l := busy(repo, slot)
	l.Idle = true
	return l
}

func TestPlanStarts(t *testing.T) {
	many := make([]Job, 10)
	for i := range many {
		many[i] = job("a", i)
	}
	cfg4 := cfg2
	cfg4.MaxJobs = 4
	for name, c := range map[string]struct {
		jobs    []Job
		live    []Live
		cfg     Config
		max     map[string]int
		blocked map[string]bool
		want    []Start
	}{
		"oldest first across repos":     {jobs: []Job{job("a", 3), job("b", 1), job("a", 2)}, cfg: cfg2, want: []Start{{"b", 1}, {"a", 1}}},
		"never above MaxJobs":           {jobs: many, live: []Live{busy("b", 1)}, cfg: cfg2, want: []Start{{"a", 1}}},
		"full host":                     {jobs: many, live: []Live{busy("b", 1), busy("b", 2)}, cfg: cfg2},
		"over the limit after a change": {jobs: many, live: []Live{busy("b", 1), busy("b", 2), busy("b", 3)}, cfg: cfg2},
		"idle runner covers a job":      {jobs: []Job{job("a", 1)}, live: []Live{idle("a", 1)}, cfg: cfg2},
		"idle runner covers only one":   {jobs: []Job{job("a", 1), job("a", 2)}, live: []Live{idle("a", 1)}, cfg: cfg2, want: []Start{{"a", 2}}},
		"idle runner of another repo":   {jobs: []Job{job("a", 1)}, live: []Live{idle("b", 1)}, cfg: cfg2, want: []Start{{"a", 1}}},
		"per-repo max":                  {jobs: []Job{job("a", 1), job("b", 2)}, live: []Live{busy("a", 1)}, cfg: cfg2, max: map[string]int{"a": 1}, want: []Start{{"b", 1}}},
		"per-repo max within one plan":  {jobs: many, cfg: cfg4, max: map[string]int{"a": 2}, want: []Start{{"a", 1}, {"a", 2}}},
		"labels ignore case":            {jobs: []Job{job("a", 1, "Self-Hosted", "docker", "linux")}, cfg: cfg2, want: []Start{{"a", 1}}},
		"label the runner lacks":        {jobs: []Job{job("a", 1, "self-hosted", "gpu")}, cfg: cfg2},
		"job for GitHub's runners":      {jobs: []Job{job("a", 1, "ubuntu-latest")}, cfg: cfg2},
		"no labels":                     {jobs: []Job{{Repo: "a"}}, cfg: cfg2},
		"lowest free slot":              {jobs: []Job{job("a", 1), job("a", 2)}, live: []Live{busy("a", 1), busy("a", 3)}, cfg: cfg4, want: []Start{{"a", 2}, {"a", 4}}},
		"blocked repo is skipped":       {jobs: []Job{job("a", 1), job("b", 2)}, cfg: cfg2, blocked: map[string]bool{"a": true}, want: []Start{{"b", 1}}},
	} {
		if got := PlanStarts(c.jobs, c.live, c.cfg, c.max, c.blocked); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}

func TestIdleRules(t *testing.T) {
	jobA, gpu := []Job{job("a", 1)}, []Job{job("a", 1, "self-hosted", "gpu")}
	starting := Live{Pair: Pair{Repo: "a", Slot: 1}, Idle: true}
	for name, c := range map[string]struct {
		live Live
		jobs []Job
		age  time.Duration
		want bool
	}{
		"19s, empty queue":        {idle("a", 1), nil, 19 * time.Second, false},
		"21s, empty queue":        {idle("a", 1), nil, 21 * time.Second, true},
		"21s, only another label": {idle("a", 1), gpu, 21 * time.Second, true},
		"21s, only another repo":  {idle("b", 1), jobA, 21 * time.Second, true},
		"21s, job waiting":        {idle("a", 1), jobA, 21 * time.Second, false},
		"121s, job waiting":       {idle("a", 1), jobA, 121 * time.Second, true},
		"busy":                    {busy("a", 1), nil, time.Hour, false},
		"still starting":          {starting, nil, time.Hour, false},
	} {
		if got := len(IdleToRemove(c.jobs, []Live{c.live}, cfg2.Labels, t0.Add(c.age))) == 1; got != c.want {
			t.Errorf("%s: removed = %v, want %v", name, got, c.want)
		}
	}
}
