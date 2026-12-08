package preview

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/nice-bills/foresight/internal/fork"
	"github.com/nice-bills/foresight/internal/rpc"
)

// StartStopper is a node whose wait for readiness can be cancelled (SIGINT).
// fork.Node implements it; test fakes may not.
type StartStopper interface {
	StartContext(ctx context.Context, timeout time.Duration) error
}

// startNode starts n, cancelling the wait when ctx is cancelled.
func startNode(ctx context.Context, n Node, timeout time.Duration) error {
	if sc, ok := n.(StartStopper); ok {
		return sc.StartContext(ctx, timeout)
	}
	return n.Start(timeout)
}

// stopOnCancel calls stop when ctx is cancelled, so Ctrl-C/SIGTERM does not
// leave the ~2GB node this run started behind. The returned func detaches the
// callback before the run's own Stop and waits for it to finish, so the two
// Stops are never concurrent (context.AfterFunc's stop does not wait).
func stopOnCancel(ctx context.Context, stop func()) func() {
	if ctx == nil || ctx.Done() == nil {
		return func() {}
	}
	detach := make(chan struct{})
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		select {
		case <-ctx.Done():
			stop()
		case <-detach:
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(detach)
			<-exited
		})
	}
}

// setupCold is the cold path shared by a proposal preview and an ordinary// transaction preview: claim the shared cold node for the whole run, reset the
// copy, start it and register the Ctrl-C stop. The caller must call cleanup
// (which stops the node and drops the claim) when the run is over.
//
// The claim comes first because Reset stops the unit and replaces the data
// dir: without the claim a second cold run would delete the first one's chain
// mid-run and both would read whatever answers on the port.
func setupCold(ctx context.Context, n Node, cfg *fork.NodeConfig, lockWait, timeout time.Duration, tm *Timings) (*rpc.Client, func(), error) {
	release, err := lockCold(n, lockWait)
	if err != nil {
		return nil, nil, err
	}
	if err := n.Reset(); err != nil {
		release()
		return nil, nil, err
	}
	if cfg != nil {
		cn, ok := n.(interface{ Configure(fork.NodeConfig) error })
		if !ok {
			release()
			return nil, nil, fmt.Errorf("NodeConfig set but the node cannot be configured")
		}
		if err := cn.Configure(*cfg); err != nil {
			release()
			return nil, nil, err
		}
	}
	if tm != nil {
		tm.lap(&tm.Reset)
	}
	unregister := stopOnCancel(ctx, n.Stop)
	if err := startNode(ctx, n, timeout); err != nil {
		// A failed Start may have left the unit running (a bind failure is
		// caught, a crash in the wait is not): never leak it.
		unregister()
		n.Stop()
		release()
		return nil, nil, err
	}
	if tm != nil {
		tm.lap(&tm.NodeUp)
	}
	cleanup := func() {
		unregister()
		n.Stop()
		release()
	}
	return rpc.New(n.RPCURL()), cleanup, nil
}

// waitCommitted waits until the chain has committed a block after height, then
// settle longer. The validator set is updated at the end of a block, so a
// snapshot taken in the transaction's own block can miss it; a warm node's idle
// block makes "after the tx height" a real block boundary, not a guess.
func waitCommitted(c *rpc.Client, height int64, settle time.Duration) {
	if height > 0 {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if h, _, err := c.Height(); err == nil && h > height {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if settle <= 0 {
		settle = 2500 * time.Millisecond
	}
	time.Sleep(settle)
}
