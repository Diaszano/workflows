package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSecondInstanceIsRefused(t *testing.T) {
	dir := t.TempDir()
	first, err := acquireLock(dir, "daemon")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acquireLock(dir, "daemon"); err == nil || !strings.Contains(err.Error(), fmt.Sprint(os.Getpid())) {
		t.Errorf("err = %v, want one naming PID %d", err, os.Getpid())
	}
	if other, err := acquireLock(dir, "another"); err != nil {
		t.Errorf("another Docker daemon must be free: %v", err)
	} else {
		other.Close()
	}
	first.Close()
	again, err := acquireLock(dir, "daemon")
	if err != nil {
		t.Errorf("after release: %v", err)
	} else {
		again.Close()
	}
}

func TestDownAsksWhenBusy(t *testing.T) {
	for name, c := range map[string]struct {
		state       RunnerState
		input       string
		interactive bool
		want        bool
	}{
		"busy, s":           {RunnerBusy, "s\n", true, true},
		"busy, n":           {RunnerBusy, "n\n", true, false},
		"busy, enter":       {RunnerBusy, "\n", true, false},
		"busy, end of file": {RunnerBusy, "", true, false},
		"busy, no terminal": {RunnerBusy, "s\n", false, false},
		"idle":              {RunnerIdle, "", false, true},
		"gone, no terminal": {RunnerGone, "", false, false}, // may still be uploading its log
	} {
		r := newRig(t)
		r.host.add("a", 1, 1, true)
		r.host.add("a", 2, 2, false)
		r.gh.state[1] = c.state
		var out bytes.Buffer
		err := down(context.Background(), r.gh, r.host, strings.NewReader(c.input), c.interactive, &out)
		if removed := len(r.host.pairs) == 0; removed != c.want || (err == nil) != c.want {
			t.Errorf("%s: removed = %v, err = %v\n%s", name, removed, err, &out)
		}
		if c.want && r.gh.count("delete a 1") != 1 {
			t.Errorf("%s: registration left behind: %v", name, r.gh.calls)
		}
	}
}

func TestStatusOutput(t *testing.T) {
	r := newRig(t, "a", "b", "c")
	r.host.add("a", 1, 1, true)
	r.host.add("b", 1, 2, true)
	r.gh.state[1] = RunnerBusy
	r.gh.jobs["a"] = []Job{job("a", 1), job("a", 2), job("a", 3, "ubuntu-latest")}
	var out bytes.Buffer
	if err := status(context.Background(), r.gh, r.host, cfg2, 4321, t0.Add(192*time.Second), &out); err != nil {
		t.Fatal(err)
	}
	want := `despachante: ativo (PID 4321)
vagas: 2/2
  a  vaga 1  job rodando há 3m12s
  b  vaga 1  ocioso
fila: 2
  a  2
`
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", &out, want)
	}
}

func TestStatusWhenStopped(t *testing.T) {
	r := newRig(t)
	var out bytes.Buffer
	if err := status(context.Background(), r.gh, r.host, cfg2, 0, t0, &out); err != nil || out.String() != "despachante: parado\nvagas: 0/2\nfila: 0\n" {
		t.Errorf("err = %v, got:\n%s", err, &out)
	}
}

func TestUnknownCommand(t *testing.T) {
	for _, args := range [][]string{{"meu-repo"}, {"meu-repo", "2"}, {"status", "x"}} {
		var errOut bytes.Buffer
		if code := realMain(args, &errOut); code != 2 || !strings.Contains(errOut.String(), "REPOS") {
			t.Errorf("%v: exit %d, %q", args, code, &errOut)
		}
	}
}
