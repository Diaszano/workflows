# Runner Dispatcher Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One Go process that runs the queued self-hosted jobs of every private repository on this host, oldest first, never more than `MAX_JOBS` at once, and survives losing its terminal.

**Architecture:** A loop reconciles containers from Docker, polls the GitHub REST API with ETags, and starts one runner + dind pair per job as detached Compose projects. Docker labels are the only state. Scheduling is a pure function, separate from the GitHub and Docker code.

**Tech Stack:** Go 1.27 (standard library only), Docker Compose CLI, GitHub REST API, `myoung34/github-runner` image.

**Spec:** `docs/superpowers/specs/2026-12-28-runner-dispatcher-design.md`

## Global Constraints

- `runner/dispatcher/go.mod` has no `require` line.
- `GH_TOKEN` never reaches an argument, a log line, a container or the environment of a child process. The JIT config reaches Compose only through the child environment.
- GitHub requests are serial. HTTP timeout: 30 s.
- Works on macOS arm64 and Linux x64.
- Runner and dind limits of all jobs together stay within usable memory (total − max(10%, 1 GB)), split 75% runner / 25% dind.
- Public repositories are refused, also when listed in `REPOS`.
- This repository is public: no private repository names in code, tests, docs or commits.
- User-facing messages and README in pt-BR; code comments follow the file they are in. Commits in English, Conventional Commits, no AI attribution. No `!` and no `BREAKING CHANGE:`: semantic-release would cut a new major for the consumers of the reusable workflows, which the runner does not reach.

## Review Focus

- Docker daemon or VM restarts during a job: the dead runner is cleaned up and its slot is freed, without a crash loop. → Task 5
- A workflow run with more than 100 jobs: jobs on later pages are still seen. → Task 2
- Repository names Compose rejects (`My.Repo`), or two that normalise to the same project: each gets a valid, distinct project name. → Task 4
- A typo in `.env` (`MAX_JOBS=dois`): exit at startup, naming the variable. → Task 1
- The laptop sleeps and wakes with dead connections: the request times out and the loop goes on. → Task 2

## Files

All Go files are `package main` in `runner/dispatcher/`, each with its `_test.go`.

| File | Responsibility |
| :--- | :--- |
| `config.go` | Read and validate the environment; split CPU and memory |
| `github.go` | REST client: ETag cache, pagination, rate limits, typed calls |
| `schedule.go` | Pure decisions: which repositories get a runner, which idle runners go |
| `docker.go` | Run `docker`; list, start, finish and remove pairs |
| `loop.go` | The cycle, discovery, backoff |
| `main.go` | Commands, lock, signals, logging |

## Before Task 1

- PR #28 is merged (the user merges it). The uncommitted `pick.sh`, `test-pick.sh` and the edits to `run.sh`, `README.md` and `.env.example` are dropped: this plan replaces them.
- Branch `feat/runner-dispatcher` from the updated `main`. First commit: the spec and this plan.

---

### Task 0: Throwaway check of the GitHub and image assumptions

No product code. Use a private repository, a temporary branch and a workflow with `runs-on: [self-hosted, dispatcher-probe]`, so no real job can land on the probe. Delete the branch and the runners at the end.

- [ ] **Step 1:** `gh api -X POST repos/$O/$R/actions/runners/generate-jitconfig -f name=probe-1 -F runner_group_id=1 -f 'labels[]=self-hosted' -f 'labels[]=dispatcher-probe' -f work_folder=/home/runner/work`. Expected: 201 with `encoded_jit_config`. Repeat with the fine-grained token from `.env`, if it has one.
- [ ] **Step 2:** Start the image with `--init --user runner --workdir /actions-runner --entrypoint /actions-runner/run.sh -e ACTIONS_RUNNER_INPUT_JITCONFIG`. Expected: the log shows `Listening for Jobs`. If `/actions-runner` is not writable, add `chown runner /actions-runner` to the Dockerfile and note it for Task 3.
- [ ] **Step 3:** Push the probe workflow: print `$GITHUB_WORKSPACE`, `env | cut -d= -f1`, then `sleep 60`. Expected: the workspace is under `/home/runner/work`, and `ACTIONS_RUNNER_INPUT_JITCONFIG` is not listed.
- [ ] **Step 4:** During the sleep, `gh api -X DELETE repos/$O/$R/actions/runners/$ID`. Expected: refused (record the status code), and the job finishes with success.
- [ ] **Step 5:** Write the four results in the spec, under "Verificar antes de construir", without the repository name, and commit: `docs(runner): record dispatcher probe results`.

**Gate:** if Step 4 deletes the runner, stop and go back to the user. If Step 1 or 2 fails, tell the user before planning the registration-token fallback from the spec.

---

### Task 1: Configuration and resource split

**Files:** Create `runner/dispatcher/go.mod`, `config.go`, `config_test.go`. Modify `mise.toml`.

**Interfaces — Produces:**

```go
type RepoSpec struct { Name string; Max int } // Max 0 = no limit of its own
type Host struct { CPUs int; MemBytes int64; Arch string; KVM bool }
type Config struct {
    Owner, Token string
    Repos        []RepoSpec // empty = discover
    MaxJobs      int
    Poll         time.Duration
    Labels       []string   // everything the runner registers with
    RunnerMem, DindMem int64
    Platform     string     // linux/amd64
    Warnings     []string
}
func LoadConfig(env func(string) string, ghToken func() (string, error), h Host) (Config, error)
```

- [ ] **Step 1: Write the failing tests**

| Test | Assertion |
| :--- | :--- |
| `TestDefaultsOn16GBMac` | `Host{9, 16<<30, "aarch64", false}` → `MaxJobs == 2`, `Poll == 5s`, labels `self-hosted, Linux, X64, docker` |
| `TestMemoryNeverOvercommits` | for 4, 8, 16, 64 GB and `MAX_JOBS` 1–8: `MaxJobs*(RunnerMem+DindMem) <= usable`; ratio 75/25 |
| `TestTinyHostStillRunsOneJob` | 2 CPUs, 4 GB → `MaxJobs == 1` |
| `TestReposSyntax` | `"a b:2"` → `{a,0},{b,2}`; `"a:0"`, `"a:x"`, `"a a"` are errors |
| `TestBadValueNamesTheVariable` | `MAX_JOBS=dois`, `MAX_JOBS=0`, `POLL_INTERVAL=1s` (minimum 2 s), `RUNNER_MEMORY=muito` → the error contains the variable name |
| `TestOverridesWarnWhenOvercommitted` | `RUNNER_MEMORY=10g`, `MAX_JOBS=2` on 16 GB → one warning, no error |
| `TestReplicasIsIgnoredWithWarning` | `REPLICAS=4` → a warning with `REPLICAS`; `MaxJobs` unchanged |
| `TestKVMAndArm` | KVM adds `kvm`; `RUNNER_PLATFORM=linux/arm64` gives `ARM64` |
| `TestTokenFallsBackToGh` | no `GH_TOKEN` → value from `ghToken`; both empty → error |

- [ ] **Step 2:** `go -C runner/dispatcher test ./...` → FAIL, `undefined: LoadConfig`.
- [ ] **Step 3:** Implement. Sizes accept Docker's `b/k/m/g` suffixes. `MaxJobs` default: `max(1, min(CPUs/3, usable/6 GB))`.
- [ ] **Step 4:** Tests pass.
- [ ] **Step 5:** `mise.toml`: add `go = "1.27.5"`; append `go -C runner/dispatcher vet ./...` to `lint` and `go -C runner/dispatcher test -race ./...` to `test`. `mise run ci` passes.
- [ ] **Step 6:** Commit `feat(runner): add dispatcher configuration`.

---

### Task 2: GitHub client

**Files:** Create `github.go`, `github_test.go` (all tests use `httptest`).

**Interfaces — Produces:**

```go
type Job struct { ID int64; Repo string; Labels []string; CreatedAt time.Time }
type RunnerState int // RunnerIdle, RunnerBusy, RunnerGone (404)
type GitHub struct { /* base URL, token, http.Client, ETag cache */ }
func NewGitHub(base, owner, token string) *GitHub
func (g *GitHub) Discover(ctx context.Context) ([]string, error)              // private, not archived, RUNNER_LABELS has self-hosted
func (g *GitHub) IsPrivate(ctx context.Context, repo string) (bool, error)
func (g *GitHub) QueuedJobs(ctx context.Context, repo string) ([]Job, error)  // every queued job, labels not filtered
func (g *GitHub) RunnerState(ctx context.Context, repo string, id int64) (RunnerState, error)
func (g *GitHub) JIT(ctx context.Context, repo, name string, labels []string) (id int64, config string, err error)
func (g *GitHub) DeleteRunner(ctx context.Context, repo string, id int64) (deleted bool, err error) // busy → false, nil
type RateLimited struct{ Until time.Time }
type Unauthorized struct{}
type RepoDenied struct{ Repo, Permission string } // 403/404
```

- [ ] **Step 1: Write the failing tests**

| Test | Assertion |
| :--- | :--- |
| `TestQueuedJobsInQueuedAndRunningRuns` | one `queued` run and one `in_progress` run, each with a queued job → both returned; running jobs are not |
| `TestRunInBothListsIsReadOnce` | the same run ID in the two lists → its jobs appear once |
| `TestSecondCallSendsETagAndReuses304` | second call sends `If-None-Match`; a 304 gives the same jobs |
| `TestJobsBeyondFirstPage` | 150 jobs over a `Link: rel="next"` → all 150, also when both pages answer 304 |
| `TestDiscoverFilters` | public, archived, no variable (404) and `["ubuntu-latest"]` are out; `["self-hosted","docker"]` is in |
| `TestJITBody` | body has `runner_group_id: 1`, the labels and `work_folder: "/home/runner/work"` (or the value from Task 0) |
| `TestDeleteBusyRunner` | the status recorded in Task 0 → `false, nil`; 204 and 404 → `true, nil` |
| `TestRateLimit` | `Retry-After: 7` → `Until` ≈ now+7 s; `x-ratelimit-remaining: 0` → the reset time; neither → now+60 s |
| `TestErrorsNeverContainToken` | for 401, 403, 500 and a refused connection, `err.Error()` lacks the token |
| `TestHungServerTimesOut` | with a 50 ms client timeout, a silent server returns an error instead of blocking |

- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. Cache entries hold ETag, body and next link by URL; entries not used by the last complete poll of a repository are dropped. A 403 is a rate limit when `Retry-After` is present or remaining is 0, otherwise `RepoDenied`.
- [ ] **Step 4:** Tests pass with `-race`. **Step 5:** Commit `feat(runner): add dispatcher GitHub client`.

---

### Task 3: Compose file for runner + dind pairs

**Files:** Modify `runner/compose.yml`, `runner/compose.kvm.yml`, `runner/Dockerfile`, `runner/test-android-image.sh`. Rewrite `runner/test-workspace.sh`.

**Interfaces — Produces:** Compose variables `RUNNER_JIT`, `DISPATCHER_REPO`, `DISPATCHER_SLOT`, `DISPATCHER_CREATED` (RFC 3339), `DISPATCHER_RUNNER_ID`, `CACHE_VOLUME`, plus the existing limits. Both services carry `dispatcher.repo`, `dispatcher.slot` and `dispatcher.created`; only `runner` carries `dispatcher.runner-id`. Task 4 depends on these names.

- [ ] **Step 1:** Rewrite `test-workspace.sh` to start two projects at once and check: `docker run -v` of a workspace file works through each dind; both publish port 5432 (`docker run -d -p 5432:5432`) without a conflict; the four labels are on the runner. Run it → FAIL (labels missing).
- [ ] **Step 2:** In `compose.yml`, the runner service gets `init: true`, `user: runner`, `working_dir: /actions-runner`, `entrypoint: [/actions-runner/run.sh]`, `ACTIONS_RUNNER_INPUT_JITCONFIG: ${RUNNER_JIT:-}` and the labels. Remove `REPO_URL`, `RUNNER_TOKEN`, `RUNNER_SCOPE`, `RUNNER_WORKDIR`, `EPHEMERAL`, `RUN_AS_ROOT`, `LABELS`, `RUNNER_NAME_PREFIX`, `DISABLE_AUTO_UPDATE`, `UNSET_CONFIG_VARS`. Update the header comments.
- [ ] **Step 3:** `bash runner/test-workspace.sh` and `runner/test-android-image.sh` pass; `shellcheck` is clean.
- [ ] **Step 4:** Commit `feat(runner): start runners from a JIT config`. The body says `run.sh` does not work again until Task 6.

---

### Task 4: Docker operations

**Files:** Create `docker.go`, `docker_test.go` (fake `Exec`), `docker_integration_test.go` (`//go:build docker`).

**Interfaces — Consumes:** `Config` (Task 1), Compose variables (Task 3). **Produces:**

```go
type Exec func(ctx context.Context, env []string, args ...string) (stdout string, err error) // runs "docker"
type Pair struct {
    Repo string; Slot int; RunnerID int64; Project, ContainerID string
    Started, Finished time.Time
    Running bool // false: runner exited, or only the dind is left
}
type Docker struct { /* Exec, Config, runner dir */ }
func ProjectName(repo string, slot int) string
func (d *Docker) Host(ctx context.Context) (h Host, daemonID string, err error)
func (d *Docker) Pairs(ctx context.Context) ([]Pair, error)
func (d *Docker) Build(ctx context.Context) error
func (d *Docker) Start(ctx context.Context, repo string, slot int, jit func() (id int64, config string, err error)) error
func (d *Docker) Finish(ctx context.Context, p Pair) (hadJob bool, err error)
```

- [ ] **Step 1: Write the failing tests**

| Test | Assertion |
| :--- | :--- |
| `TestProjectName` | `app`,1 → `gh-app-1`; `My.Repo`,1 matches `^[a-z0-9][a-z0-9_-]*$`; `my.repo`, `my-repo` and `My-Repo` give three different names (a short hash is added when normalising changes the name); `app-1`,1 and `app`,11 differ |
| `TestChildEnvironmentHasNoToken` | with `GH_TOKEN` and `GITHUB_TOKEN` set in the process, no `Exec` call has them in env or args |
| `TestJITOnlyInEnvironment` | the JIT value is in the env of the call that starts the runner, and in no args or error text |
| `TestStartOrder` | dind up → `docker info` answers → wipe containers, networks, volumes → workspace reset → `jit()` → runner up with `--no-deps` |
| `TestStartFailureLeavesNothing` | dind never ready, or `jit()` fails → the pair is removed and the error returned; `jit()` is not called for a dead dind |
| `TestPairsWithoutRunner` | a dind with no runner → `Running == false`, so a crash during start is cleaned |
| `TestFinishKeepsVolumes` | never passes `-v` to `down`; the log is written before removal |
| `TestFinishDropsHugeImageCache` | `docker system df` above 20 GB → removes only `<project>_dind-data` |
| `TestLogsKeepNewest50` | 55 files → the 50 newest stay |

- [ ] **Step 2:** Run → FAIL. **Step 3:** Implement. `hadJob` is true when the runner log contains `Running job:`. The dind wait is 60 s, polled each second.
- [ ] **Step 4:** Unit tests pass. **Step 5:** `go -C runner/dispatcher test -tags docker -run Integration ./...` (manual, real Docker, runner entrypoint overridden to `sleep`): start two slots, list them, finish them; volumes remain, containers do not.
- [ ] **Step 6:** Commit `feat(runner): add dispatcher Docker operations`.

---

### Task 5: Scheduling and the loop

**Files:** Create `schedule.go`, `schedule_test.go`, `loop.go`, `loop_test.go`.

**Interfaces — Consumes:** Tasks 1, 2, 4. **Produces:**

```go
type Live struct { Pair; Idle bool } // Idle: running, no job yet
type Start struct { Repo string; Slot int }
func PlanStarts(jobs []Job, live []Live, c Config, max map[string]int, blocked map[string]bool) []Start
func IdleToRemove(jobs []Job, live []Live, labels []string, now time.Time) []Live
type Loop struct { /* interfaces over GitHub and Docker, clock, logger */ }
func (l *Loop) Run(ctx context.Context) error // returns after ctx ends and idle runners are removed
```

- [ ] **Step 1: Write the failing scheduling tests**

| Test | Assertion |
| :--- | :--- |
| `TestOldestFirstAcrossRepos` | jobs a@3, b@1, a@2 with 2 free → b, a |
| `TestNeverAboveMaxJobs` | 10 jobs, `MaxJobs` 2, 1 live → 1 start |
| `TestIdleRunnerCoversAJob` | 1 queued job in `a`, 1 idle runner in `a` → none; 2 jobs → 1 |
| `TestPerRepoMax` | `a` limited to 1 and running 1: its older job waits, `b` starts |
| `TestLabels` | `[Self-Hosted, docker]` matches; `[self-hosted, gpu]` does not |
| `TestLowestFreeSlot` | slots 1 and 3 used → 2; two starts in one plan get different slots |
| `TestBlockedRepoIsSkipped` | a repository in backoff gets nothing, others do |
| `TestIdleRules` | idle 19 s → stay; 21 s with no matching job → remove; 21 s with one → stay; 121 s → remove; busy → never |

- [ ] **Step 2:** Run → FAIL. Implement. Pass. Commit `feat(runner): add dispatcher scheduling`.
- [ ] **Step 3: Write the failing loop tests** (fakes for GitHub and Docker, fake clock)

| Test | Assertion |
| :--- | :--- |
| `TestFullHostDoesNotPoll` | all slots busy → no `QueuedJobs` call; a finished runner triggers a cycle at once |
| `TestSlowStartDoesNotBlock` | one `Start` hangs → the other repository still starts, and the hanging one keeps its slot counted |
| `TestAdoptsRunningPairs` | busy pairs present at startup count against `MaxJobs` and are not touched |
| `TestDeadRunnersAfterDockerRestart` | pairs with `Running == false` → each finished once, slots reused, no backoff if they had a job |
| `TestDeleteRefusedKeepsRunner` | `DeleteRunner` returns false → no Docker removal |
| `TestGoneButAliveRunner` | `RunnerGone` with the container alive → removed only after 2 min in that state |
| `TestFastExitBacksOff` | exit under 30 s without a job → 30 s, 1 min, 2 min … 10 min; a job resets it |
| `TestRateLimitPausesPolling` | no GitHub call before `Until`; finished runners are still cleaned |
| `TestUnauthorizedStops` | `Run` returns the error; busy runners stay |
| `TestDeniedRepoWarnsOnce` | one warning; retried only at the next discovery (10 min) |
| `TestPublicRepoInReposIsRefused` | an error is logged and it is never polled |
| `TestShutdownKeepsBusyRunners` | cancel → idle ones go through `DeleteRunner`, busy ones stay, a start in progress is completed or undone |

- [ ] **Step 4:** Run → FAIL. Implement. Network and 5xx errors back off from 5 s to 2 min. Pass with `-race`. Commit `feat(runner): add dispatcher loop`.

---

### Task 6: Commands, lock and replacing `run.sh`

**Files:** Create `main.go`, `main_test.go`. Rewrite `runner/run.sh`. Delete `runner/prepare-work.sh`, `runner/test-cache-slot.sh`. Modify `.gitignore`, `runner/.env.example`.

**Interfaces — Produces:** `runner/run.sh [status|down]`; exit codes 0 (normal stop), 1 (error), 2 (usage). Lock: `~/.local/state/gh-dispatcher/<daemon ID>.lock`.

- [ ] **Step 1: Write the failing tests:** `TestSecondInstanceIsRefused` (the message names the running PID); `TestDownRefusesWhileActive`; `TestDownAsksWhenBusy` (anything but `s` cancels; no terminal cancels); `TestStatusOutput` (slots in use, one line per job with repository and duration, queued count per repository); `TestUnknownCommand` (exit 2).
- [ ] **Step 2:** Run → FAIL. Implement; pass. The first SIGINT/SIGTERM drains, SIGHUP does the same, a second signal exits at once.
- [ ] **Step 3:** `run.sh` loads `.env`, runs `go build -o .dispatcher ./dispatcher` (Go caches it) and `exec`s the binary with the arguments. Without Go: `Go não encontrado: rode "mise install" na raiz do repositório`. An old call (`run.sh <repo> 2`) exits 2 and points to `REPOS`.
- [ ] **Step 4:** `.gitignore`: `runner/.dispatcher`, `runner/logs/`. `.env.example`: the variables and the four token permissions from the spec; `REPLICAS` removed.
- [ ] **Step 5:** `mise run ci` passes. Commit `feat(runner): replace run.sh with the dispatcher`.

---

### Task 7: README, services and the real run

**Files:** Modify `README.md`. Create `runner/gh-dispatcher.service`, `runner/com.diaszano.gh-dispatcher.plist`.

- [ ] **Step 1:** Service files. systemd user unit: `KillMode=process`, `Restart=on-failure`, `RestartSec=10`. launchd: `caffeinate -i` around `run.sh`, `RunAtLoad`, `KeepAlive` only on failure. Paths are placeholders the README tells the reader to replace. `plutil -lint` passes.
- [ ] **Step 2:** README section "Runner próprio": setup, `REPOS` and `MAX_JOBS`, stop versus `down`, services (with `loginctl enable-linger`), known limits from the spec, how to delete the old `gh-<repo>` volumes and `cache_slot` lock files. Remove text about replicas and `flock`.
- [ ] **Step 3: Real run** (ask the user first: it takes real jobs). `MAX_JOBS=2`, 4 jobs in 2 private repositories, one an Android build. Check: never more than 2 running; all succeed; `kill -9` of the dispatcher mid-job kills none and the restart adopts them; closing the terminal kills none; `docker inspect` of the containers has no `GH_TOKEN`.
- [ ] **Step 4:** Record what was and was not tested (Linux x64 and KVM, if not run) in the README limits. Commit `docs(runner): document the dispatcher`. Open the PR as a draft.
