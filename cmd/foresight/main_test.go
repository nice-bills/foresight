package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nice-bills/foresight/internal/fork"
)

func TestPlanPreviewModes(t *testing.T) {
	tx := filepath.Join(t.TempDir(), "tx.json")
	if err := os.WriteFile(tx, []byte(`{"msg":[{"@type":"/bank.MsgSend","from_address":"g1x","to_address":"g1y","amount":"1ugnot"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		f       previewFlags
		mode    string
		title   string
		wantErr string
	}{
		{"no mode", previewFlags{}, "", "", "exactly one"},
		{"two modes", previewFlags{proposal: "p.gno", msgCall: "a,b"}, "", "", "exactly one"},
		{"proposal", previewFlags{proposal: "/tmp/p.gno"}, modeProposal, "p.gno", ""},
		{"proposal title", previewFlags{proposal: "/tmp/p.gno", title: "T"}, modeProposal, "T", ""},
		{"tx", previewFlags{txFile: tx}, modeTx, "tx.json", ""},
		{"call", previewFlags{msgCall: "gno.land/r/x/y,Do,1"}, modeCall, "gno.land/r/x/y.Do", ""},
		{"bad call", previewFlags{msgCall: "onlyapath"}, "", "", "-msg-call wants"},
		{"setup in tx mode", previewFlags{txFile: tx, setup: []string{"d=p"}}, "", "", "only apply to -proposal"},
		{"setup proposal in call mode", previewFlags{msgCall: "a,b", setupProps: []string{"x.gno"}}, "", "", "only apply to -proposal"},
		{"fast and warm", previewFlags{proposal: "p.gno", fast: true, warm: true}, "", "", "warm nodes always"},
		{"missing tx file", previewFlags{txFile: filepath.Join(t.TempDir(), "nope")}, "", "", "no such file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := planPreview(c.f)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.mode != c.mode || p.title != c.title {
				t.Fatalf("mode %q title %q", p.mode, p.title)
			}
			if p.warm != c.f.warm || p.fast != c.f.fast {
				t.Fatalf("flags lost: %+v", p)
			}
			if c.mode != modeProposal && len(p.raw) == 0 {
				t.Fatal("transaction not prepared")
			}
		})
	}
}

// The keybase paths are rooted at -root, and both preview modes use the
// ordinary stand-in key by default.
func TestPlanPreviewKeys(t *testing.T) {
	p, err := planPreview(previewFlags{proposal: "body.gno", root: "/repo"})
	if err != nil {
		t.Fatal(err)
	}
	if p.keys.Bin != "/repo/bin/gnokey" || p.keys.Home != "/repo/data/local/keys" {
		t.Fatalf("keys %+v", p.keys)
	}
	if p.keys.Remote != "127.0.0.1:26657" {
		t.Fatalf("remote %q", p.keys.Remote)
	}
}

func TestPlanPreviewDeploySpec(t *testing.T) {
	p, err := planPreview(previewFlags{proposal: "body.gno", setup: []string{"dir=gno.land/r/x/y"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.setup) != 1 || p.setup[0].Dir != "dir" || p.setup[0].Path != "gno.land/r/x/y" {
		t.Fatalf("%+v", p.setup)
	}
	if _, err := planPreview(previewFlags{proposal: "body.gno", setup: []string{"nodir"}}); err == nil {
		t.Fatal("a -deploy without = was accepted")
	}
}

// --- warm lease selection ---

type fakeLease struct {
	url, remote string
	released    bool
	refill      bool
}

func (l *fakeLease) URL() string    { return l.url }
func (l *fakeLease) Remote() string { return l.remote }
func (l *fakeLease) Release(refill bool) {
	l.released, l.refill = true, refill
}

type fakePool struct {
	lease warmLease
	err   error
	ctx   context.Context
}

func (p *fakePool) Acquire(ctx context.Context) (warmLease, error) {
	p.ctx = ctx
	return p.lease, p.err
}

func TestTakeWarmFallback(t *testing.T) {
	var logs []string
	logf := func(f string, a ...any) { logs = append(logs, f) }
	ok := &fakePool{lease: &fakeLease{url: "http://127.0.0.1:26667", remote: "127.0.0.1:26667"}}

	cases := []struct {
		name     string
		open     func() (warmPool, error)
		fallback bool
		wantErr  bool
		wantNil  bool
	}{
		{"pool ok", func() (warmPool, error) { return ok, nil }, true, false, false},
		{"no pool, fallback", func() (warmPool, error) { return nil, errors.New("no base") }, true, false, true},
		{"no pool, no fallback", func() (warmPool, error) { return nil, errors.New("no base") }, false, true, true},
		{"not ready, fallback", func() (warmPool, error) { return &fakePool{err: errors.New("timeout")}, nil }, true, false, true},
		{"not ready, no fallback", func() (warmPool, error) { return &fakePool{err: errors.New("timeout")}, nil }, false, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			logs = nil
			l, err := takeWarm(context.Background(), c.open, time.Second, c.fallback, logf)
			if c.wantErr != (err != nil) {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if c.wantNil != (l == nil) {
				t.Fatalf("lease = %v, wantNil %v", l, c.wantNil)
			}
			if c.wantNil && err == nil && len(logs) == 0 {
				t.Fatal("a silent fallback: the operator must see why")
			}
		})
	}

	// A cancelled run must not wait for a node: the lease wait inherits the
	// preview's context.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p := &fakePool{err: context.Canceled}
	if _, err := takeWarm(ctx, func() (warmPool, error) { return p, nil }, time.Hour, false, logf); err == nil {
		t.Fatal("a cancelled run got a lease")
	}
	if p.ctx == nil || p.ctx.Err() == nil {
		t.Fatal("the pool was not given the cancelled context")
	}
}

// A leased node must also be the one gnokey talks to: otherwise the RPC reads
// and the transactions land on different chains.
func TestPlanUseLeasePointsKeysAtTheNode(t *testing.T) {
	p := previewPlan{keys: fork.Keys{Remote: "127.0.0.1:26657"}}
	p.useLease(&fakeLease{remote: "127.0.0.1:26677"})
	if p.keys.Remote != "127.0.0.1:26677" {
		t.Fatalf("remote %q", p.keys.Remote)
	}
}

// S7: `watch -once` must cancel on SIGINT so its deferred node cleanup runs.
// Before, it used context.WithTimeout(Background), so Ctrl-C took Go's default
// exit and left the ~2 GB foresight-preview node running.
func TestWatchOnceContextCancelsOnSignal(t *testing.T) {
	ctx, stop := watchOnceContext(time.Hour)
	defer stop()
	if ctx.Err() != nil {
		t.Fatalf("fresh once-context is already done: %v", ctx.Err())
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("SIGINT did not cancel the run-once context")
	}
}
