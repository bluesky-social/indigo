package eventmgr

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/cmd/relay/stream"
	"github.com/bluesky-social/indigo/cmd/relay/stream/persist/diskpersist"
	lexutil "github.com/bluesky-social/indigo/lex/util"
	"github.com/bluesky-social/indigo/util"
	"github.com/ipfs/go-cid"
	mh "github.com/multiformats/go-multihash"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const (
	testDID           = "did:example:123"
	testEventsPerFile = 10

	// Live events persisted once the subscriber is known to be receiving
	// them. Five is enough to roll the log file again under the subscriber.
	testLiveEvents = 5

	// Subscribe adds the subscriber on its own goroutine a moment after its
	// replay ends, and a live event persisted before that reaches nobody. The
	// test persists live events until one reaches the subscriber; this bounds
	// how many it spends doing so.
	testMaxHandoffEvents = 500

	// Upper bound on every wait, so a subscriber that stalls fails the test
	// instead of hanging it.
	testTimeout = 20 * time.Second
)

// fixedUID resolves every DID to the same user ID.
type fixedUID uint64

func (u fixedUID) DidToUid(context.Context, string) (uint64, error) {
	return uint64(u), nil
}

// replayNotifier is a persister that reports when its first Playback call has
// returned. Subscribe replays from disk on its own goroutine and gives no
// other sign that the replay is over. The test holds live events back until
// then: one persisted earlier could be picked up by the replay, and the seq at
// which Subscribe hands over to live events would differ from run to run.
type replayNotifier struct {
	*diskpersist.DiskPersistence

	once     sync.Once
	replayed chan struct{}
}

func (p *replayNotifier) Playback(ctx context.Context, since int64, cb func(*stream.XRPCStreamEvent) error) error {
	err := p.DiskPersistence.Playback(ctx, since, cb)
	p.once.Do(func() { close(p.replayed) })
	return err
}

func testCid(t *testing.T) cid.Cid {
	t.Helper()
	c, err := cid.NewPrefixV1(cid.Raw, mh.SHA2_256).Sum(make([]byte, 32))
	if err != nil {
		t.Fatalf("building a test CID: %v", err)
	}
	return c
}

// persistCommits persists n commit events, flushes them to disk, and returns
// the sequence number of the last one.
func persistCommits(t *testing.T, dp *diskpersist.DiskPersistence, n int) int64 {
	t.Helper()
	var last int64
	for range n {
		evt := &stream.XRPCStreamEvent{
			RepoCommit: &atproto.SyncSubscribeRepos_Commit{
				Repo:   testDID,
				Commit: lexutil.LexLink(testCid(t)),
				Time:   time.Now().Format(util.ISO8601),
			},
		}
		if err := dp.Persist(t.Context(), evt); err != nil {
			t.Fatalf("Persist: %v", err)
		}
		last = evt.Sequence()
	}
	if err := dp.Flush(t.Context()); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	return last
}

// newPersister returns a persister running over a log that one relay process
// per entry in runs has written to: each persists that many events and is shut
// down, and the last one is returned still running. wantStarts is the first
// seq of every log file the runs must leave behind, so a test fails loudly if
// the log does not have the shape it is about.
func newPersister(t *testing.T, runs []int, wantStarts []int64) *diskpersist.DiskPersistence {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "relay.sqlite")))
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	t.Cleanup(func() {
		sqlDB, err := db.DB()
		if err != nil {
			t.Errorf("db.DB: %v", err)
			return
		}
		if err := sqlDB.Close(); err != nil {
			t.Errorf("closing the sqlite database: %v", err)
		}
	})

	start := func() *diskpersist.DiskPersistence {
		t.Helper()
		opts := diskpersist.DefaultDiskPersistOptions()
		opts.EventsPerFile = testEventsPerFile
		dp, err := diskpersist.NewDiskPersistence(dir, "", db, opts)
		if err != nil {
			t.Fatalf("NewDiskPersistence: %v", err)
		}
		dp.SetUidSource(fixedUID(123))
		return dp
	}

	var dp *diskpersist.DiskPersistence
	for i, n := range runs {
		if i > 0 {
			if err := dp.Shutdown(t.Context()); err != nil {
				t.Fatalf("Shutdown: %v", err)
			}
		}
		dp = start()
		persistCommits(t, dp, n)
	}
	t.Cleanup(func() {
		// t.Context() is already canceled when cleanup functions run.
		if err := dp.Shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})

	var starts []int64
	if err := db.Model(&diskpersist.LogFileRef{}).Order("seq_start asc").Pluck("seq_start", &starts).Error; err != nil {
		t.Fatalf("listing log files: %v", err)
	}
	if !slices.Equal(starts, wantStarts) {
		t.Fatalf("log file starts = %v, want %v", starts, wantStarts)
	}
	return dp
}

// subscribeAndFollow subscribes at the cursor since and returns the sequence
// number of every event the subscriber is sent, in order: the replay from
// disk, then live events persisted while it is subscribed, through last.
func subscribeAndFollow(t *testing.T, dp *diskpersist.DiskPersistence, since int64) (got []int64, last int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), testTimeout)
	defer cancel()

	persister := &replayNotifier{DiskPersistence: dp, replayed: make(chan struct{})}
	em := NewEventManager(persister)

	// Live events reach the filter and replayed ones do not, so the first
	// call is the proof that the subscriber has left replay and been added.
	// A background flush can run the filter off the test goroutine.
	var live atomic.Bool
	out, unsubscribe, err := em.Subscribe(ctx, "subscribe-restart-test", func(*stream.XRPCStreamEvent) bool {
		live.Store(true)
		return true
	}, &since)
	if err != nil {
		t.Fatalf("Subscribe(since=%d): %v", since, err)
	}
	defer func() {
		unsubscribe()
		// Subscribe's goroutine closes out as it exits. Wait for that, so
		// the goroutine is gone before the persister under it shuts down.
		timeout := time.NewTimer(testTimeout)
		defer timeout.Stop()
		for {
			select {
			case _, open := <-out:
				if !open {
					return
				}
			case <-timeout.C:
				t.Errorf("Subscribe(since=%d): channel still open %v after unsubscribing", since, testTimeout)
				return
			}
		}
	}()

	for replaying := true; replaying; {
		select {
		case evt, open := <-out:
			if !open {
				t.Fatalf("Subscribe(since=%d) closed its channel during replay, after seqs %v", since, got)
			}
			got = append(got, evt.Sequence())
		case <-persister.replayed:
			replaying = false
		case <-ctx.Done():
			t.Fatalf("Subscribe(since=%d) still replaying after %v, delivered seqs %v", since, testTimeout, got)
		}
	}

	// Subscribe finishes its handoff only once a live event arrives.
	for n := 0; !live.Load(); n++ {
		if n == testMaxHandoffEvents {
			t.Fatalf("Subscribe(since=%d) took no live event out of %d persisted after its replay, through seq %d", since, n, last)
		}
		last = persistCommits(t, dp, 1)
	}
	last = persistCommits(t, dp, testLiveEvents)

	for len(got) == 0 || got[len(got)-1] < last {
		select {
		case evt, open := <-out:
			if !open {
				t.Fatalf("Subscribe(since=%d) closed its channel before seq %d, after seqs %v", since, last, got)
			}
			got = append(got, evt.Sequence())
		case <-ctx.Done():
			t.Fatalf("Subscribe(since=%d) had not delivered seq %d after %v, delivered seqs %v", since, last, testTimeout, got)
		}
	}
	return got, last
}

// seqRange returns first through last inclusive.
func seqRange(first, last int64) []int64 {
	seqs := make([]int64, 0, last-first+1)
	for seq := first; seq <= last; seq++ {
		seqs = append(seqs, seq)
	}
	return seqs
}

// After a restart the persister reopens its newest log file and appends to
// it, so that file ends up holding more than EventsPerFile events. A
// subscriber whose cursor falls inside that file must get every later event:
// the rest of that file, the files after it, and then live events.
func TestSubscribeFromCursorInFileOpenAcrossRestart(t *testing.T) {
	tests := []struct {
		name  string
		since int64
	}{
		{"cursor in the full file before it", 15},
		{"cursor inside the file open across the restart", 23},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Seqs 1 through 25, a restart, then 26 through 53. The file
			// starting at seq 21 was open across the restart and holds 21
			// through 35.
			dp := newPersister(t, []int{25, 28}, []int64{0, 11, 21, 36, 46})
			got, last := subscribeAndFollow(t, dp, tt.since)
			if want := seqRange(tt.since+1, last); !slices.Equal(got, want) {
				t.Errorf("Subscribe(since=%d) delivered seqs %v, want every seq from %d through %d once, in order",
					tt.since, got, tt.since+1, last)
			}
		})
	}
}

// The log rolls to a new file every EventsPerFile events, with no restart
// involved. A subscriber whose replay catches up just after a roll has the
// last event of a file as its last seq, and Subscribe plays back from that
// seq to reach the live events. Nothing may be lost between the two.
func TestSubscribeWhenReplayEndsAtLastEventOfFile(t *testing.T) {
	// Seqs 1 through 20: two full files, and the newest file still empty.
	dp := newPersister(t, []int{20}, []int64{0, 11, 21})

	const since = 15
	got, last := subscribeAndFollow(t, dp, since)
	if want := seqRange(since+1, last); !slices.Equal(got, want) {
		t.Errorf("Subscribe(since=%d) delivered seqs %v, want every seq from %d through %d once, in order",
			since, got, since+1, last)
	}
}
