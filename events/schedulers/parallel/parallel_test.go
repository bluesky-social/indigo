package parallel

import (
	"context"
	"sync"
	"testing"
	"time"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/events"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/require"
)

func schedulerTestEvent(seq int64) *events.XRPCStreamEvent {
	return &events.XRPCStreamEvent{RepoCommit: &comatproto.SyncSubscribeRepos_Commit{Seq: seq}}
}

func schedulerCounterValue(t *testing.T, counter prometheus.Counter) float64 {
	t.Helper()
	var metric dto.Metric
	require.NoError(t, counter.Write(&metric))
	return metric.GetCounter().GetValue()
}

func requireProcessedSeq(t *testing.T, processed <-chan int64, want int64) {
	t.Helper()
	select {
	case got := <-processed:
		require.Equal(t, want, got)
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for event %d", want)
	}
}

func TestSchedulerRejectsFullRepoQueue(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	processed := make(chan int64, 8)
	sched := NewScheduler(2, 2, t.Name(), func(_ context.Context, evt *events.XRPCStreamEvent) error {
		seq := evt.Sequence()
		if seq == 1 {
			close(started)
			<-release
		}
		processed <- seq
		return nil
	})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer func() {
		unblock()
		sched.Shutdown()
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	repo := "did:example:one"
	queueLen := func() int {
		sched.lk.Lock()
		defer sched.lk.Unlock()
		return len(sched.active[repo])
	}

	require.NoError(t, sched.AddWork(ctx, repo, schedulerTestEvent(1)))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the first event")
	}
	require.NoError(t, sched.AddWork(ctx, repo, schedulerTestEvent(2)))
	require.NoError(t, sched.AddWork(ctx, repo, schedulerTestEvent(3)))
	require.Equal(t, 2, queueLen())

	err := sched.AddWork(ctx, repo, schedulerTestEvent(4))
	require.ErrorIs(t, err, ErrQueueFull)
	require.Equal(t, 2, queueLen(), "a rejected event must not be appended")
	require.Equal(t, float64(1), schedulerCounterValue(t, sched.itemsRejected))

	require.NoError(t, sched.AddWork(ctx, "did:example:two", schedulerTestEvent(4)), "another repo remains eligible")
	requireProcessedSeq(t, processed, 4)
	unblock()
	requireProcessedSeq(t, processed, 1)
	requireProcessedSeq(t, processed, 2)
	requireProcessedSeq(t, processed, 3)

	require.NoError(t, sched.AddWork(ctx, repo, schedulerTestEvent(5)), "draining makes queue space available")
	requireProcessedSeq(t, processed, 5)
	require.Equal(t, float64(5), schedulerCounterValue(t, sched.itemsAdded), "rejected events are not counted as added")
}

func TestSchedulerZeroQueueLimit(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	sched := NewScheduler(1, 0, t.Name(), func(_ context.Context, evt *events.XRPCStreamEvent) error {
		if evt.Sequence() == 1 {
			close(started)
		}
		<-release
		return nil
	})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer func() {
		unblock()
		sched.Shutdown()
	}()

	repo := "did:example:zero"
	require.NoError(t, sched.AddWork(t.Context(), repo, schedulerTestEvent(1)))
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the first event")
	}
	err := sched.AddWork(t.Context(), repo, schedulerTestEvent(2))
	require.ErrorIs(t, err, ErrQueueFull)
	require.Equal(t, float64(1), schedulerCounterValue(t, sched.itemsRejected))
}
