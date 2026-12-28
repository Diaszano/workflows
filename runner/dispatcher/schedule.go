package main

import (
	"slices"
	"strings"
	"time"
)

// Live is a taken slot. Idle means its runner has no job yet, including one still starting.
type Live struct {
	Pair
	Idle bool
}

type Start struct {
	Repo string
	Slot int
}

const (
	idleGrace = 20 * time.Second // nothing queued for it: another host took the job, or it was cancelled
	idleLimit = 2 * time.Minute  // a job is queued but GitHub does not hand it over
)

// matches reports whether a runner with these labels can take the job. GitHub ignores case.
func matches(j Job, labels []string) bool {
	return len(j.Labels) > 0 && !slices.ContainsFunc(j.Labels, func(want string) bool {
		return !slices.ContainsFunc(labels, func(have string) bool { return strings.EqualFold(have, want) })
	})
}

// PlanStarts picks which repositories get the free slots, oldest job first. max holds only the repositories
// with a limit of their own. GitHub, not the dispatcher, decides which of a repository's jobs a runner takes.
func PlanStarts(jobs []Job, live []Live, c Config, max map[string]int, blocked map[string]bool) []Start {
	free := c.MaxJobs - len(live)
	taken := map[string]map[int]bool{}
	idle := map[string]int{}
	take := func(repo string, slot int) {
		if taken[repo] == nil {
			taken[repo] = map[int]bool{}
		}
		taken[repo][slot] = true
	}
	for _, l := range live {
		take(l.Repo, l.Slot)
		if l.Idle {
			idle[l.Repo]++
		}
	}
	queue := slices.Clone(jobs)
	slices.SortStableFunc(queue, func(a, b Job) int { return a.CreatedAt.Compare(b.CreatedAt) })
	var starts []Start
	for _, j := range queue {
		if free <= 0 {
			break
		}
		if !matches(j, c.Labels) || blocked[j.Repo] {
			continue
		}
		if idle[j.Repo] > 0 {
			idle[j.Repo]--
			continue
		}
		if limit := max[j.Repo]; limit > 0 && len(taken[j.Repo]) >= limit {
			continue
		}
		// The lowest slot has the warmest cache
		slot := 1
		for taken[j.Repo][slot] {
			slot++
		}
		take(j.Repo, slot)
		starts = append(starts, Start{j.Repo, slot})
		free--
	}
	return starts
}

// IdleToRemove lists runners that hold a slot without a job. live must hold only repositories whose queue was
// just read: an unknown queue is not an empty one.
func IdleToRemove(jobs []Job, live []Live, labels []string, now time.Time) []Live {
	waiting := map[string]bool{}
	for _, j := range jobs {
		if matches(j, labels) {
			waiting[j.Repo] = true
		}
	}
	var remove []Live
	for _, l := range live {
		if !l.Idle || !l.Running {
			continue
		}
		if age := now.Sub(l.Started); age > idleLimit || (age > idleGrace && !waiting[l.Repo]) {
			remove = append(remove, l)
		}
	}
	return remove
}
