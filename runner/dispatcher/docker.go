package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Exec runs docker with exactly env and returns its stdout.
type Exec func(ctx context.Context, env []string, args ...string) (string, error)

// Pair is the runner and dind of one job, read back from Docker labels.
type Pair struct {
	Repo                 string
	Slot                 int
	RunnerID             int64
	Project, ContainerID string // ContainerID is the runner's; empty when only the dind exists
	Started, Finished    time.Time
	Running              bool
	OOM                  bool // a container of the pair hit its memory limit
}

type Docker struct {
	run   Exec
	dir   string // runner/
	cfg   Config
	kvm   bool
	owner string // uid:gid of the runner user, read from the image
	sleep func(context.Context, time.Duration)
}

const (
	dindWait       = 60 // seconds
	maxImageCache  = 20e9
	keepLogs       = 50
	pullTimeout    = 10 * time.Minute // the first start downloads the dind image
	removalTimeout = 2 * time.Minute
	stepTimeout    = time.Minute // a hung daemon must not hold the slot, or the loop, forever
)

func NewDocker(run Exec, dir string) *Docker {
	return &Docker{run: run, dir: dir, sleep: func(ctx context.Context, d time.Duration) {
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
	}}
}

// dockerCLI goes through the CLI, not the SDK: the CLI follows the user's Docker context.
func dockerCLI(dir string) Exec {
	return func(ctx context.Context, env []string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "docker", args...)
		cmd.Dir, cmd.Env = dir, env
		// Own process group: a Ctrl-C in the terminal must not interrupt a docker command halfway
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) } // and its plugins
		cmd.WaitDelay = 5 * time.Second
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(stderr.String())
			return stdout.String(), fmt.Errorf("docker %s: %w: %s", args[0], err, msg[max(0, len(msg)-500):])
		}
		return stdout.String(), nil
	}
}

// childEnv is this process's environment without credentials.
func childEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return strings.HasSuffix(name, "_TOKEN") || name == "RUNNER_JIT"
	})
}

var projectChars = regexp.MustCompile(`[^a-z0-9_-]`)

// ProjectName is the Compose project of a slot. Compose accepts fewer characters than GitHub, so a name that has
// to change gets a hash: my.repo and my-repo must not share volumes.
func ProjectName(repo string, slot int) string {
	name := projectChars.ReplaceAllString(strings.ToLower(repo), "-")
	if name != repo {
		name = fmt.Sprintf("%s-%x", name, sha256.Sum256([]byte(repo)))[:len(name)+7]
	}
	return fmt.Sprintf("gh-%s-%d", name, slot)
}

func (d *Docker) Host(ctx context.Context) (Host, string, error) {
	out, err := d.run(ctx, childEnv(), "info", "--format", "{{json .}}")
	if err != nil {
		return Host{}, "", err
	}
	var info struct {
		ID           string
		NCPU         int
		MemTotal     int64
		Architecture string
	}
	if err := json.Unmarshal([]byte(out), &info); err != nil || info.NCPU == 0 {
		return Host{}, "", errors.New("o Docker não respondeu")
	}
	if st, err := os.Stat("/dev/kvm"); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		d.kvm = true
	}
	return Host{CPUs: info.NCPU, MemBytes: info.MemTotal, Arch: info.Architecture, KVM: d.kvm}, info.ID, nil
}

func (d *Docker) compose(ctx context.Context, project string, env []string, args ...string) (string, error) {
	base := []string{"compose", "-p", project, "-f", "compose.yml"}
	if d.kvm {
		base = append(base, "-f", "compose.kvm.yml")
	}
	return d.run(ctx, env, append(base, args...)...)
}

func (d *Docker) slotEnv(repo string, slot int, extra ...string) []string {
	project := ProjectName(repo, slot)
	env := append(childEnv(),
		"DISPATCHER_REPO="+repo,
		"DISPATCHER_SLOT="+strconv.Itoa(slot),
		"DISPATCHER_CREATED="+time.Now().UTC().Format(time.RFC3339),
		"CACHE_VOLUME="+project+"-cache-"+strings.TrimPrefix(d.cfg.Platform, "linux/"),
		"RUNNER_MEMORY="+strconv.FormatInt(d.cfg.RunnerMem, 10),
		"DIND_MEMORY="+strconv.FormatInt(d.cfg.DindMem, 10),
		"RUNNER_PLATFORM="+d.cfg.Platform,
	)
	return append(env, extra...)
}

// Build builds the runner image and reads the uid of its user, which has to own the workspace.
func (d *Docker) Build(ctx context.Context) error {
	if _, err := d.compose(ctx, "gh-dispatcher", d.slotEnv("", 0), "build", "-q", "runner"); err != nil {
		return err
	}
	image := "gh-runner:local"
	if d.kvm {
		image = "gh-runner-android:local"
	}
	out, err := d.run(ctx, childEnv(), "run", "--rm", "--network", "none", "--platform", d.cfg.Platform,
		"--entrypoint", "sh", image, "-c", "echo $(id -u runner):$(id -g runner)")
	d.owner = strings.TrimSpace(out)
	return err
}

// Pairs lists every pair on the host. An error never means "none": that would overcommit the host.
func (d *Docker) Pairs(ctx context.Context) ([]Pair, error) {
	ctx, cancel := context.WithTimeout(ctx, stepTimeout)
	defer cancel()
	var out string
	for attempt := 0; ; attempt++ {
		ids, err := d.run(ctx, childEnv(), "ps", "-aq", "--no-trunc", "--filter", "label=dispatcher.repo")
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(ids) == "" {
			return nil, nil
		}
		// A pair may be removed between the two commands
		if out, err = d.run(ctx, childEnv(), append([]string{"inspect"}, strings.Fields(ids)...)...); err == nil {
			break
		} else if attempt == 2 {
			return nil, err
		}
	}
	var containers []struct {
		ID    string `json:"Id"`
		State struct {
			Running, OOMKilled    bool
			StartedAt, FinishedAt time.Time
		}
		Config struct{ Labels map[string]string }
	}
	if err := json.Unmarshal([]byte(out), &containers); err != nil {
		return nil, fmt.Errorf("docker inspect: %w", err)
	}
	pairs := map[string]*Pair{}
	dindUp := map[string]bool{}
	for _, c := range containers {
		l := c.Config.Labels
		project := l["com.docker.compose.project"]
		slot, err := strconv.Atoi(l["dispatcher.slot"])
		if l["dispatcher.repo"] == "" || err != nil {
			continue // started by hand
		}
		p := pairs[project]
		if p == nil {
			p = &Pair{Repo: l["dispatcher.repo"], Slot: slot, Project: project}
			pairs[project] = p
		}
		p.OOM = p.OOM || c.State.OOMKilled
		if l["com.docker.compose.service"] == "dind" {
			dindUp[project] = c.State.Running
			continue
		}
		p.RunnerID, _ = strconv.ParseInt(l["dispatcher.runner-id"], 10, 64)
		p.ContainerID, p.Running = c.ID, c.State.Running
		p.Started, p.Finished = c.State.StartedAt, c.State.FinishedAt
	}
	var list []Pair
	for project, p := range pairs {
		p.Running = p.Running && dindUp[project] // the runner lives in the dind's network
		list = append(list, *p)
	}
	slices.SortFunc(list, func(a, b Pair) int {
		return cmp.Or(strings.Compare(a.Repo, b.Repo), cmp.Compare(a.Slot, b.Slot))
	})
	return list, nil
}

// wipe removes what a job left in the slot's dind, except images and build cache.
const wipe = `c=$(docker ps -aq); [ -z "$c" ] || docker rm -f $c >/dev/null
docker network prune -f >/dev/null; docker volume prune -af >/dev/null
find /home/runner/work -mindepth 1 -delete`

// Start brings up a pair. jit is only called once the dind is ready, so a broken Docker registers no runner.
// A failure before jit leaves nothing behind. After it, the pair stays: its runner may be up, with a job.
func (d *Docker) Start(ctx context.Context, repo string, slot int, jit func() (int64, string, error)) (err error) {
	project := ProjectName(repo, slot)
	env := d.slotEnv(repo, slot)
	registered := false
	defer func() {
		if err != nil && !registered {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removalTimeout)
			defer cancel()
			_, downErr := d.compose(ctx, project, env, "down", "--remove-orphans", "-t", "5")
			err = errors.Join(err, downErr)
		}
	}()
	pull, cancel := context.WithTimeout(ctx, pullTimeout)
	defer cancel()
	if _, err := d.compose(pull, project, env, "up", "-d", "dind"); err != nil {
		return err
	}
	ready, cancel := context.WithTimeout(ctx, 2*dindWait*time.Second)
	defer cancel()
	for i := 0; ; i++ {
		if _, err := d.compose(ready, project, env, "exec", "-T", "dind", "docker", "info"); err == nil {
			break
		} else if ctx.Err() != nil {
			return ctx.Err()
		} else if i == dindWait || ready.Err() != nil {
			return fmt.Errorf("o dind não respondeu: %w", err)
		}
		d.sleep(ctx, time.Second)
	}
	script := "set -e\n" + wipe + "\nchown " + d.owner + " /home/runner/work"
	clean, cancel := context.WithTimeout(ctx, removalTimeout)
	defer cancel()
	if _, err := d.compose(clean, project, env, "exec", "-T", "dind", "sh", "-c", script); err != nil {
		return err
	}
	id, config, err := jit()
	if err != nil {
		return err
	}
	// From here on, stopping halfway could kill a job that has just started
	registered = true
	ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), removalTimeout)
	defer cancel()
	run := append(slices.Clone(env), "RUNNER_JIT="+config, "DISPATCHER_RUNNER_ID="+strconv.FormatInt(id, 10))
	if _, err := d.compose(ctx, project, run, "up", "-d", "--no-deps", "--no-build", "runner"); err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), config, "***"))
	}
	return nil
}

// Wait returns when the container stops, or ctx ends.
func (d *Docker) Wait(ctx context.Context, containerID string) {
	if _, err := d.run(ctx, childEnv(), "wait", containerID); err != nil {
		d.sleep(ctx, 5*time.Second) // the caller tries again: do not spin while Docker is down
	}
}

// Finish saves the runner's log and removes the pair, keeping its volumes. An error means the slot is still taken.
func (d *Docker) Finish(ctx context.Context, p Pair) (hadJob bool, err error) {
	read, cancel := context.WithTimeout(ctx, stepTimeout)
	defer cancel()
	if p.ContainerID != "" {
		log, err := d.run(read, childEnv(), "logs", p.ContainerID)
		if err != nil {
			slog.Warn("não li o log do runner", "repo", p.Repo, "erro", err)
		}
		hadJob = strings.Contains(log, "Running job:")
		if err := d.saveLog(p, log); err != nil {
			slog.Warn("não gravei o log do runner", "repo", p.Repo, "erro", err)
		}
	}
	env := d.slotEnv(p.Repo, p.Slot)
	// Best effort: the dind may be dead, and Start wipes again
	clean, cancel := context.WithTimeout(ctx, stepTimeout)
	defer cancel()
	d.compose(clean, p.Project, env, "exec", "-T", "dind", "sh", "-c", wipe)
	df, _ := d.compose(clean, p.Project, env, "exec", "-T", "dind", "docker", "system", "df", "--format", "{{json .}}")
	ctx, cancel = context.WithTimeout(ctx, removalTimeout)
	defer cancel()
	if _, err := d.compose(ctx, p.Project, env, "down", "--remove-orphans", "-t", "5"); err != nil {
		return hadJob, err
	}
	if imageCache(df) > maxImageCache {
		slog.Info("cache de imagens passou de 20 GB: apagado", "repo", p.Repo, "vaga", p.Slot)
		if _, err := d.run(ctx, childEnv(), "volume", "rm", p.Project+"_dind-data"); err != nil {
			slog.Warn("não apaguei o cache de imagens", "repo", p.Repo, "erro", err)
		}
	}
	return hadJob, nil
}

func (d *Docker) saveLog(p Pair, log string) error {
	dir := filepath.Join(d.dir, "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := fmt.Sprintf("%s-%s-%d.log", p.Repo, p.Started.Local().Format("20060102-150405"), p.RunnerID)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(log), 0o600); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.log"))
	if err != nil || len(files) <= keepLogs {
		return err
	}
	age := map[string]time.Time{}
	for _, f := range files {
		if st, err := os.Stat(f); err == nil {
			age[f] = st.ModTime()
		}
	}
	slices.SortFunc(files, func(a, b string) int { return age[a].Compare(age[b]) })
	for _, f := range files[:len(files)-keepLogs] {
		os.Remove(f)
	}
	return nil
}

// imageCache adds up images and build cache from `docker system df`, in bytes. Unreadable output counts as 0.
func imageCache(df string) float64 {
	var total float64
	for line := range strings.Lines(df) {
		var row struct{ Type, Size string }
		if json.Unmarshal([]byte(line), &row) != nil || (row.Type != "Images" && row.Type != "Build Cache") {
			continue
		}
		i := strings.LastIndexAny(row.Size, "0123456789.") + 1
		n, _ := strconv.ParseFloat(row.Size[:i], 64)
		total += n * map[string]float64{"B": 1, "kB": 1e3, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12}[row.Size[i:]]
	}
	return total
}
