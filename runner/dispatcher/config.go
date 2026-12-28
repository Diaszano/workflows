package main

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// RepoSpec is one entry of REPOS. Max 0 means no limit besides MAX_JOBS.
type RepoSpec struct {
	Name string
	Max  int
}

// Host describes the Docker daemon, not the machine: on macOS the VM is smaller than the host.
type Host struct {
	CPUs     int
	MemBytes int64
	Arch     string
	KVM      bool
}

type Config struct {
	Owner, Token       string
	Repos              []RepoSpec // empty = discover
	MaxJobs            int
	Poll               time.Duration
	Labels             []string // everything the runner registers with
	RunnerMem, DindMem int64    // bytes per job
	Platform           string
	Warnings           []string
}

const (
	gigabyte    = int64(1) << 30
	memPerJob   = 6 * gigabyte // a Gradle build asks for a 4 GB heap
	cpusPerJob  = 3
	minPoll     = 2 * time.Second
	defaultPoll = 5 * time.Second
)

var repoName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func LoadConfig(env func(string) string, ghToken func() (string, error), h Host) (Config, error) {
	get := func(name, fallback string) string {
		if v := strings.TrimSpace(env(name)); v != "" {
			return v
		}
		return fallback
	}
	c := Config{Owner: get("OWNER", "Diaszano"), Poll: defaultPoll, Platform: get("RUNNER_PLATFORM", "linux/amd64")}

	if c.Token = get("GH_TOKEN", ""); c.Token == "" {
		token, err := ghToken()
		if token = strings.TrimSpace(token); err != nil || token == "" {
			return c, errors.New("sem acesso ao GitHub: preencha GH_TOKEN em runner/.env ou rode gh auth login")
		}
		c.Token = token
	}

	var err error
	if c.Repos, err = parseRepos(env("REPOS")); err != nil {
		return c, err
	}

	usable := h.MemBytes - max(h.MemBytes/10, gigabyte)
	c.MaxJobs = max(1, min(h.CPUs/cpusPerJob, int(usable/memPerJob)))
	if v := get("MAX_JOBS", ""); v != "" {
		if c.MaxJobs, err = strconv.Atoi(v); err != nil || c.MaxJobs < 1 {
			return c, fmt.Errorf("MAX_JOBS=%q: use um número a partir de 1", v)
		}
	}
	if v := get("POLL_INTERVAL", ""); v != "" {
		if c.Poll, err = time.ParseDuration(v); err != nil || c.Poll < minPoll {
			return c, fmt.Errorf("POLL_INTERVAL=%q: use uma duração a partir de %v, como 5s", v, minPoll)
		}
	}

	share := usable / int64(c.MaxJobs)
	if c.RunnerMem, err = parseSize("RUNNER_MEMORY", get("RUNNER_MEMORY", ""), share/4*3); err != nil {
		return c, err
	}
	if c.DindMem, err = parseSize("DIND_MEMORY", get("DIND_MEMORY", ""), share/4); err != nil {
		return c, err
	}
	if c.RunnerMem == 0 || c.DindMem == 0 {
		c.Warnings = append(c.Warnings, "memória sem limite (0): um job pode derrubar os outros")
	} else if c.RunnerMem+c.DindMem > share {
		c.Warnings = append(c.Warnings, fmt.Sprintf(
			"RUNNER_MEMORY + DIND_MEMORY passam da memória útil com MAX_JOBS=%d: os jobs juntos podem estourar a máquina", c.MaxJobs))
	}
	if env("REPLICAS") != "" {
		c.Warnings = append(c.Warnings, "REPLICAS não existe mais e foi ignorada: use MAX_JOBS")
	}

	arch, ok := map[string]string{"linux/amd64": "X64", "linux/arm64": "ARM64"}[c.Platform]
	if !ok {
		return c, fmt.Errorf("RUNNER_PLATFORM=%q: use linux/amd64 ou linux/arm64", c.Platform)
	}
	c.Labels = []string{"self-hosted", "Linux", arch}
	for l := range strings.SplitSeq(get("LABELS", "docker"), ",") {
		if l = strings.TrimSpace(l); l != "" && !slices.Contains(c.Labels, l) {
			c.Labels = append(c.Labels, l)
		}
	}
	if h.KVM && !slices.Contains(c.Labels, "kvm") {
		c.Labels = append(c.Labels, "kvm")
	}
	return c, nil
}

func parseRepos(v string) ([]RepoSpec, error) {
	var repos []RepoSpec
	seen := map[string]bool{}
	for _, field := range strings.Fields(v) {
		name, limit, limited := strings.Cut(field, ":")
		r := RepoSpec{Name: name}
		if limited {
			var err error
			if r.Max, err = strconv.Atoi(limit); err != nil || r.Max < 1 {
				return nil, fmt.Errorf("REPOS: %q: o máximo é um número a partir de 1", field)
			}
		}
		if !repoName.MatchString(name) {
			return nil, fmt.Errorf("REPOS: %q: use só o nome do repositório, sem o dono", field)
		}
		// GitHub repository names are case-insensitive
		if key := strings.ToLower(name); seen[key] {
			return nil, fmt.Errorf("REPOS: %q está repetido", name)
		} else {
			seen[key] = true
		}
		repos = append(repos, r)
	}
	return repos, nil
}

// parseSize reads Docker's memory syntax: a number with an optional b, k, m or g.
func parseSize(name, v string, fallback int64) (int64, error) {
	if v == "" {
		return fallback, nil
	}
	digits, unit := strings.ToLower(v), int64(1)
	if i := strings.IndexByte("bkmg", digits[len(digits)-1]); i >= 0 {
		digits, unit = digits[:len(digits)-1], int64(1)<<(10*i)
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n < 0 || n > math.MaxInt64/unit {
		return 0, fmt.Errorf("%s=%q: use um tamanho como 512m ou 4g", name, v)
	}
	return n * unit, nil
}
