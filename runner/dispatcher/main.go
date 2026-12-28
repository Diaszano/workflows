// Dispatcher runs the queued self-hosted jobs of several repositories on one Docker host, within one limit.
// Started by runner/run.sh, from the runner directory. Design: docs/superpowers/specs/2026-12-28-runner-dispatcher-design.md
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const usage = `uso: runner/run.sh           roda o despachante
     runner/run.sh status    vagas, jobs em andamento e fila
     runner/run.sh down      remove todos os runners, inclusive os ocupados

O que atender e quantos jobs por vez ficam em runner/.env: REPOS e MAX_JOBS.
`

func main() { os.Exit(realMain(os.Args[1:], os.Stderr)) }

func realMain(args []string, stderr io.Writer) int {
	command := "run"
	if len(args) > 0 {
		command = args[0]
	}
	if len(args) > 1 || (command != "run" && command != "status" && command != "down") {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if err := execute(command); err != nil {
		fmt.Fprintln(stderr, "erro:", err)
		return 1
	}
	return 0
}

func execute(command string) error {
	ctx, stop := signalContext()
	defer stop()
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat("compose.yml"); err != nil {
		return errors.New("rode pelo runner/run.sh")
	}
	docker := NewDocker(dockerCLI(dir), dir)
	host, daemon, err := docker.Host(ctx)
	if err != nil {
		return err
	}
	cfg, err := LoadConfig(os.Getenv, func() (string, error) {
		cmd := exec.CommandContext(ctx, "gh", "auth", "token")
		cmd.Env = childEnv()
		out, err := cmd.Output()
		return string(out), err
	}, host)
	if err != nil {
		return err
	}
	docker.cfg = cfg
	gh := NewGitHub("https://api.github.com", cfg.Owner, cfg.Token)

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	locks := filepath.Join(home, ".local", "state", "gh-dispatcher")
	lock, lockErr := acquireLock(locks, daemon)
	if lock != nil {
		defer lock.Close()
	}

	if command == "status" {
		if lock != nil {
			lock.Close() // only a probe: a dispatcher may start meanwhile
		}
		pid := 0
		var held lockHeld
		if errors.As(lockErr, &held) {
			pid = held.pid
		} else if lockErr != nil {
			return lockErr
		}
		return status(ctx, gh, docker, cfg, pid, time.Now(), os.Stdout)
	}
	if lockErr != nil {
		return lockErr
	}
	if command == "down" {
		info, err := os.Stdin.Stat()
		return down(ctx, gh, docker, os.Stdin, err == nil && info.Mode()&os.ModeCharDevice != 0, os.Stdout)
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(log)
	for _, w := range cfg.Warnings {
		log.Warn(w)
	}
	log.Info("preparando a imagem do runner")
	if err := docker.Build(ctx); err != nil {
		return err
	}
	log.Info("despachante no ar", "max_jobs", cfg.MaxJobs, "labels", strings.Join(cfg.Labels, ","),
		"memória_runner_mb", cfg.RunnerMem>>20, "memória_dind_mb", cfg.DindMem>>20)
	return NewLoop(gh, docker, cfg, log).Run(ctx)
}

// signalContext ends at the first signal, so the loop stops cleanly; the second one exits at once.
func signalContext() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-signals
		cancel()
		<-signals
		os.Exit(1)
	}()
	// With the terminal gone, writing the log would kill the process before it stops cleanly
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	return ctx, func() { signal.Stop(signals); cancel() }
}

type lockHeld struct{ pid int }

func (e lockHeld) Error() string {
	return fmt.Sprintf("já há um despachante neste Docker (PID %d)", e.pid)
}

// acquireLock allows one dispatcher per Docker daemon, whatever copy of the repository it runs from.
// The kernel releases the lock when the process ends, even if it is killed.
func acquireLock(dir, daemon string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	name := projectChars.ReplaceAllString(strings.ToLower(daemon), "-") + ".lock"
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		defer f.Close()
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, err
		}
		var held lockHeld
		fmt.Fscan(f, &held.pid)
		return nil, held
	}
	if err := f.Truncate(0); err != nil {
		f.Close()
		return nil, err
	}
	fmt.Fprintln(f, os.Getpid())
	return f, nil
}

// down removes every pair, asking first when that kills a job.
func down(ctx context.Context, gh githubAPI, host dockerAPI, in io.Reader, interactive bool, out io.Writer) error {
	pairs, err := host.Pairs(ctx)
	if err != nil {
		return err
	}
	jobs := 0
	for _, p := range pairs {
		if !p.Running {
			continue
		}
		state, err := gh.RunnerState(ctx, p.Repo, p.RunnerID)
		if err != nil {
			fmt.Fprintf(out, "%s vaga %d: não sei se há um job (%v)\n", p.Repo, p.Slot, err)
		} else if state == RunnerIdle {
			continue
		} else if state == RunnerGone {
			fmt.Fprintf(out, "%s vaga %d: o GitHub não conhece mais o runner; o job pode estar terminando\n", p.Repo, p.Slot)
		} else {
			fmt.Fprintf(out, "%s vaga %d: job em andamento\n", p.Repo, p.Slot)
		}
		jobs++
	}
	if jobs > 0 {
		if !interactive {
			return errors.New("há jobs em andamento: rode em um terminal para confirmar")
		}
		fmt.Fprintf(out, "Matar %d job(s)? [s/N] ", jobs)
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if !strings.EqualFold(strings.TrimSpace(answer), "s") {
			return errors.New("cancelado")
		}
	}
	var failed []error
	for _, p := range pairs {
		if _, err := host.Finish(ctx, p); err != nil {
			failed = append(failed, err)
			continue
		}
		fmt.Fprintf(out, "%s vaga %d: removido\n", p.Repo, p.Slot)
		if p.RunnerID != 0 {
			// Best effort: GitHub drops an offline one-job runner by itself
			gh.DeleteRunner(ctx, p.Repo, p.RunnerID)
		}
	}
	return errors.Join(failed...)
}

func status(ctx context.Context, gh githubAPI, host dockerAPI, cfg Config, pid int, now time.Time, out io.Writer) error {
	pairs, err := host.Pairs(ctx)
	if err != nil {
		return err
	}
	if pid != 0 {
		fmt.Fprintf(out, "despachante: ativo (PID %d)\n", pid)
	} else {
		fmt.Fprintln(out, "despachante: parado")
	}
	fmt.Fprintf(out, "vagas: %d/%d\n", len(pairs), cfg.MaxJobs)
	for _, p := range pairs {
		what := "encerrando"
		if p.Running {
			state, err := gh.RunnerState(ctx, p.Repo, p.RunnerID)
			switch {
			case err != nil:
				what = "estado desconhecido: " + err.Error()
			case state == RunnerBusy:
				what = "job rodando há " + now.Sub(p.Started).Round(time.Second).String()
			case state == RunnerIdle:
				what = "ocioso"
			}
		}
		fmt.Fprintf(out, "  %s  vaga %d  %s\n", p.Repo, p.Slot, what)
	}

	var repos []string
	for _, r := range cfg.Repos {
		repos = append(repos, r.Name)
	}
	if len(repos) == 0 {
		if repos, err = gh.Discover(ctx); errors.As(err, new(RepoDenied)) {
			fmt.Fprintln(out, "aviso:", err)
		} else if err != nil {
			return err
		}
	}
	total := 0
	var lines strings.Builder
	for _, repo := range repos {
		jobs, err := gh.QueuedJobs(ctx, repo)
		if err != nil {
			fmt.Fprintf(&lines, "  %s  %v\n", repo, err)
			continue
		}
		n := 0
		for _, j := range jobs {
			if matches(j, cfg.Labels) {
				n++
			}
		}
		if n > 0 {
			fmt.Fprintf(&lines, "  %s  %d\n", repo, n)
		}
		total += n
	}
	fmt.Fprintf(out, "fila: %d\n%s", total, &lines)
	return nil
}
