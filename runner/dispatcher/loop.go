package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"
)

type githubAPI interface {
	Discover(ctx context.Context) ([]string, error)
	IsPrivate(ctx context.Context, repo string) (bool, error)
	QueuedJobs(ctx context.Context, repo string) ([]Job, error)
	RunnerState(ctx context.Context, repo string, id int64) (RunnerState, error)
	JIT(ctx context.Context, repo, name string, labels []string) (int64, string, error)
	DeleteRunner(ctx context.Context, repo string, id int64) (bool, error)
}

type dockerAPI interface {
	Pairs(ctx context.Context) ([]Pair, error)
	Start(ctx context.Context, repo string, slot int, jit func() (int64, string, error)) error
	Finish(ctx context.Context, p Pair) (hadJob bool, err error)
	Wait(ctx context.Context, containerID string) // returns when the container stops
}

const (
	discoverEvery = 10 * time.Minute
	fastExit      = 30 * time.Second
	finishRetry   = 30 * time.Second
	goneLimit     = 2 * time.Minute
	busyCheck     = time.Minute
	shutdownLimit = 2 * time.Minute
)

// backoff doubles from first to max at each failure in a row.
type backoff struct {
	fails int
	until time.Time
}

func (b backoff) next(now time.Time, first, max time.Duration) backoff {
	return backoff{b.fails + 1, now.Add(min(max, first<<min(b.fails, 20)))}
}

// Loop owns all its state from one goroutine. Slow Docker work runs in others, which hand their outcome back
// through results as a function for the loop to apply.
type Loop struct {
	gh   githubAPI
	host dockerAPI
	cfg  Config
	log  *slog.Logger
	now  func() time.Time

	results chan func()
	pending int               // starts and finishes in progress
	working map[string]Live   // the slots they hold, by project
	unsure  map[string]string // project -> repo, finishing without knowing yet whether it had a job
	waiting map[string]bool   // containers with a Wait in progress
	taken   map[string]bool   // projects holding a slot, for the log

	repos      []RepoSpec
	discovered time.Time
	denied     map[string]bool // no access; not polled until the next discovery
	warned     map[string]bool

	busy    map[int64]time.Time // runners known to have a job, and when GitHub was last asked
	gone    map[int64]time.Time // runners GitHub forgot, since when
	holdOff map[string]time.Time
	crashes map[string]backoff // by repo
	network backoff
	docker  backoff
	paused  time.Time // rate limit
}

func NewLoop(gh githubAPI, host dockerAPI, cfg Config, log *slog.Logger) *Loop {
	return &Loop{
		gh: gh, host: host, cfg: cfg, log: log, now: time.Now,
		results: make(chan func()), working: map[string]Live{}, unsure: map[string]string{}, waiting: map[string]bool{}, taken: map[string]bool{},
		denied: map[string]bool{}, warned: map[string]bool{},
		busy: map[int64]time.Time{}, gone: map[int64]time.Time{}, holdOff: map[string]time.Time{}, crashes: map[string]backoff{},
	}
}

// Run dispatches until ctx ends, then removes idle runners. Runners with a job stay: the next Run adopts them.
func (l *Loop) Run(ctx context.Context) error {
	for {
		if err := l.cycle(ctx); err != nil {
			l.drain()
			return err
		}
		select {
		case <-ctx.Done():
			l.drain()
			l.removeIdle(context.WithoutCancel(ctx))
			return nil
		case apply := <-l.results:
			apply()
		case <-time.After(l.cfg.Poll):
		}
	}
}

func (l *Loop) drain() {
	for l.pending > 0 {
		(<-l.results)()
	}
}

// cycle only returns errors that make going on pointless.
func (l *Loop) cycle(ctx context.Context) error {
	now := l.now()
	if ctx.Err() != nil || now.Before(l.docker.until) {
		return nil
	}
	pairs, err := l.host.Pairs(ctx)
	if err != nil {
		if ctx.Err() == nil {
			l.docker = l.docker.next(now, 5*time.Second, 2*time.Minute)
			l.log.Error("o Docker não respondeu", "erro", err, "tento_em", l.docker.until.Sub(now))
		}
		return nil
	}
	l.docker = backoff{}

	live, err := l.reconcile(ctx, pairs)
	if err != nil {
		return l.apiFailed(ctx, err)
	}
	if l.quiet(now) {
		return nil
	}
	if err := l.discover(ctx); err != nil {
		return l.apiFailed(ctx, err)
	}
	// With every slot busy there is nothing to decide, so the queue is not read
	if len(live) >= l.cfg.MaxJobs && !slices.ContainsFunc(live, func(v Live) bool { return v.Idle }) {
		return nil
	}

	var jobs []Job
	limits := map[string]int{}
	for _, r := range l.repos {
		if l.denied[r.Name] {
			continue
		}
		found, err := l.gh.QueuedJobs(ctx, r.Name)
		if errors.As(err, new(RepoDenied)) {
			l.deny(r.Name, err)
			continue
		}
		if err != nil {
			// A partial queue would break the order and make idle runners look useless
			return l.apiFailed(ctx, err)
		}
		delete(l.warned, r.Name)
		limits[r.Name] = r.Max
		jobs = append(jobs, found...)
	}
	l.network = backoff{}

	for _, v := range IdleToRemove(jobs, live, l.cfg.Labels, now) {
		if err := l.removeRunner(ctx, v.Pair); err != nil {
			return l.apiFailed(ctx, err)
		}
		// Without a pause, a job GitHub never hands over would take the slot again, ahead of every newer one
		stuck := slices.ContainsFunc(jobs, func(j Job) bool { return j.Repo == v.Repo && matches(j, l.cfg.Labels) })
		if _, removed := l.working[v.Project]; removed && stuck {
			l.crashed(v.Repo, "o GitHub não entregou o job ao runner", errors.New("job parado na fila"))
		}
	}
	blocked := map[string]bool{}
	for repo, b := range l.crashes {
		blocked[repo] = now.Before(b.until)
	}
	for _, repo := range l.unsure {
		blocked[repo] = true
	}
	for _, s := range PlanStarts(jobs, live, l.cfg, limits, blocked) {
		l.start(ctx, s)
	}
	return nil
}

// reconcile turns what Docker shows into taken slots, and cleans the pairs whose runner stopped.
func (l *Loop) reconcile(ctx context.Context, pairs []Pair) ([]Live, error) {
	now := l.now()
	var live []Live
	for _, v := range l.working {
		live = append(live, v)
	}
	present := map[int64]bool{}
	clear(l.taken)
	for project := range l.working {
		l.taken[project] = true
	}
	for _, p := range pairs {
		l.taken[p.Project] = true
		present[p.RunnerID] = true
		if _, ok := l.working[p.Project]; ok {
			continue
		}
		if !p.Running {
			live = append(live, Live{Pair: p})
			if !now.Before(l.holdOff[p.Project]) {
				l.finish(ctx, p, false)
			}
			continue
		}
		l.watch(ctx, p.ContainerID)
		v := Live{Pair: p}
		asked, known := l.busy[p.RunnerID]
		if now.Sub(asked) >= busyCheck && !l.denied[p.Repo] && !l.quiet(now) {
			state, err := l.gh.RunnerState(ctx, p.Repo, p.RunnerID)
			switch {
			case errors.As(err, new(RepoDenied)):
				l.deny(p.Repo, err)
			case err != nil:
				return nil, err
			case state == RunnerBusy:
				l.busy[p.RunnerID] = now
				delete(l.gone, p.RunnerID)
				if !known {
					l.log.Info("job em andamento", "repo", p.Repo, "vaga", p.Slot)
				}
			case state == RunnerIdle && known:
				l.busy[p.RunnerID] = now // the job has just ended
			case state == RunnerGone:
				if l.gone[p.RunnerID].IsZero() {
					l.gone[p.RunnerID] = now
				} else if now.Sub(l.gone[p.RunnerID]) > goneLimit {
					l.finish(ctx, p, false)
				}
			}
		}
		_, forgotten := l.gone[p.RunnerID]
		_, known = l.busy[p.RunnerID]
		v.Idle = !known && !forgotten
		live = append(live, v)
	}
	for id := range l.busy {
		if !present[id] {
			delete(l.busy, id)
		}
	}
	for id := range l.gone {
		if !present[id] {
			delete(l.gone, id)
		}
	}
	return live, nil
}

// discover refreshes the repositories served: REPOS, or every private one that asks for a self-hosted runner.
func (l *Loop) discover(ctx context.Context) error {
	now := l.now()
	if !l.discovered.IsZero() && now.Sub(l.discovered) < discoverEvery {
		return nil
	}
	var repos []RepoSpec
	if len(l.cfg.Repos) > 0 {
		for _, r := range l.cfg.Repos {
			private, err := l.gh.IsPrivate(ctx, r.Name)
			switch {
			case errors.As(err, new(RepoDenied)):
				l.warnOnce(r.Name, err)
			case err != nil:
				return err
			case !private:
				l.log.Error("repositório público recusado: um PR de fork rodaria código nesta máquina", "repo", r.Name)
			default:
				repos = append(repos, r)
			}
		}
	} else {
		names, err := l.gh.Discover(ctx)
		if errors.As(err, new(RepoDenied)) {
			l.warnOnce("", err)
		} else if err != nil {
			return err
		}
		for _, name := range names {
			repos = append(repos, RepoSpec{Name: name})
		}
	}
	if l.discovered.IsZero() || !slices.Equal(repos, l.repos) {
		names := make([]string, len(repos))
		for i, r := range repos {
			names[i] = r.Name
		}
		l.log.Info("repositórios atendidos", "total", len(repos), "repos", strings.Join(names, " "))
	}
	l.repos, l.discovered = repos, now
	clear(l.denied)
	return nil
}

func (l *Loop) deny(repo string, err error) {
	l.denied[repo] = true
	l.warnOnce(repo, err)
}

func (l *Loop) warnOnce(key string, err error) {
	if !l.warned[key] {
		l.warned[key] = true
		l.log.Warn(err.Error())
	}
}

// quiet reports whether GitHub must be left alone for now.
func (l *Loop) quiet(now time.Time) bool {
	return now.Before(l.paused) || now.Before(l.network.until)
}

func (l *Loop) apiFailed(ctx context.Context, err error) error {
	var limited RateLimited
	switch {
	case ctx.Err() != nil:
		return nil
	case errors.As(err, new(Unauthorized)):
		return err
	case errors.As(err, &limited):
		l.paused = limited.Until
		l.log.Warn(err.Error())
	default:
		now := l.now()
		l.network = l.network.next(now, 5*time.Second, 2*time.Minute)
		l.log.Warn("não consultei o GitHub", "erro", err, "tento_em", l.network.until.Sub(now))
	}
	return nil
}

// launch runs work in the background and applies its outcome in the loop's goroutine.
func (l *Loop) launch(project string, v Live, work func() (apply func())) {
	l.pending++
	l.taken[project] = true
	l.working[project] = v
	go func() {
		apply := work()
		l.results <- func() {
			l.pending--
			delete(l.working, project)
			delete(l.unsure, project)
			apply()
		}
	}()
}

func (l *Loop) start(ctx context.Context, s Start) {
	project := ProjectName(s.Repo, s.Slot)
	v := Live{Pair: Pair{Repo: s.Repo, Slot: s.Slot, Project: project}, Idle: true}
	l.launch(project, v, func() func() {
		var id int64
		err := l.host.Start(ctx, s.Repo, s.Slot, func() (int64, string, error) {
			var config string
			var err error
			id, config, err = l.gh.JIT(ctx, s.Repo, runnerName(), l.cfg.Labels)
			return id, config, err
		})
		if err != nil && id != 0 {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
			defer cancel()
			if _, delErr := l.gh.DeleteRunner(ctx, s.Repo, id); delErr != nil {
				err = errors.Join(err, delErr)
			}
		}
		return func() {
			if err != nil {
				delete(l.taken, project)
			}
			switch {
			case err == nil:
				l.log.Info("runner no ar", "repo", s.Repo, "vaga", s.Slot, "em_uso", l.usage())
			case ctx.Err() == nil:
				l.crashed(s.Repo, "o runner não subiu", err)
			}
		}
	})
}

// finish removes a pair. removed means the dispatcher chose to: an idle runner is not a crash.
func (l *Loop) finish(ctx context.Context, p Pair, removed bool) {
	_, known := l.busy[p.RunnerID]
	if !known && !removed {
		l.unsure[p.Project] = p.Repo
	}
	now := l.now()
	l.launch(p.Project, Live{Pair: p}, func() func() {
		hadJob, err := l.host.Finish(context.WithoutCancel(ctx), p)
		return func() {
			if err != nil {
				l.holdOff[p.Project] = l.now().Add(finishRetry)
				l.log.Error("não removi o runner", "repo", p.Repo, "vaga", p.Slot, "erro", err)
				return
			}
			delete(l.holdOff, p.Project)
			delete(l.taken, p.Project)
			end := p.Finished
			if end.Before(p.Started) {
				end = now
			}
			ran := end.Sub(p.Started).Round(time.Second)
			if p.OOM {
				l.log.Warn("o job passou do limite de memória", "repo", p.Repo, "vaga", p.Slot)
			}
			switch {
			case removed:
				l.log.Info("runner ocioso removido", "repo", p.Repo, "vaga", p.Slot, "em_uso", l.usage())
			case hadJob || known:
				delete(l.crashes, p.Repo)
				l.log.Info("job terminado", "repo", p.Repo, "vaga", p.Slot, "duração", ran, "em_uso", l.usage())
			case p.ContainerID != "" && !p.Started.IsZero() && ran < fastExit: // one that never started was counted by start
				l.crashed(p.Repo, "o runner saiu sem pegar job", fmt.Errorf("durou %v; veja runner/logs", ran))
			}
		}
	})
}

func (l *Loop) crashed(repo, msg string, err error) {
	now := l.now()
	l.crashes[repo] = l.crashes[repo].next(now, fastExit, 10*time.Minute)
	l.log.Error(msg, "repo", repo, "erro", err, "tento_em", l.crashes[repo].until.Sub(now))
}

// removeRunner removes an idle runner, unless GitHub says it has just taken a job.
func (l *Loop) removeRunner(ctx context.Context, p Pair) error {
	if l.denied[p.Repo] {
		return nil
	}
	deleted, err := l.gh.DeleteRunner(ctx, p.Repo, p.RunnerID)
	if errors.As(err, new(RepoDenied)) {
		l.deny(p.Repo, err)
		return nil
	}
	if err != nil {
		return err
	}
	if !deleted {
		l.busy[p.RunnerID] = l.now()
		return nil
	}
	l.finish(ctx, p, true)
	return nil
}

// watch wakes the loop when a runner stops, so its slot does not wait for the next poll.
func (l *Loop) watch(ctx context.Context, container string) {
	if l.waiting[container] {
		return
	}
	l.waiting[container] = true
	go func() {
		l.host.Wait(ctx, container)
		select {
		case l.results <- func() { delete(l.waiting, container) }:
		case <-ctx.Done():
		}
	}()
}

func (l *Loop) removeIdle(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, shutdownLimit)
	defer cancel()
	pairs, err := l.host.Pairs(ctx)
	if err != nil {
		l.log.Error("não listei os runners ao sair", "erro", err)
		return
	}
	jobs := 0
	for _, p := range pairs {
		if _, known := l.busy[p.RunnerID]; p.Running && !known && !l.quiet(l.now()) {
			if err := l.removeRunner(ctx, p); err != nil {
				l.log.Warn("runner ocioso continua no ar", "repo", p.Repo, "vaga", p.Slot, "erro", err)
			}
		}
		if _, known := l.busy[p.RunnerID]; p.Running && known {
			jobs++
		}
	}
	l.drain()
	l.log.Info("despachante parado; os jobs em andamento continuam", "jobs", jobs)
}

func (l *Loop) usage() string {
	return fmt.Sprintf("%d/%d", len(l.taken), l.cfg.MaxJobs)
}

// runnerName is unique: GitHub refuses a repeated name. The host tells two machines apart in GitHub's settings.
func runnerName() string {
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	return fmt.Sprintf("docker-%s-%s", host[:min(len(host), 30)], strings.ToLower(rand.Text()[:10]))
}
