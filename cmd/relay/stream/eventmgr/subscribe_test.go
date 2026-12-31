package eventmgr

import (
	"context"
	"fmt"
	"math/rand/v2"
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

// newCommit returns a commit event that has not been persisted, so it has no
// sequence number yet.
func newCommit(c cid.Cid) *stream.XRPCStreamEvent {
	return &stream.XRPCStreamEvent{
		RepoCommit: &atproto.SyncSubscribeRepos_Commit{
			Repo:   testDID,
			Commit: lexutil.LexLink(c),
			Time:   time.Now().Format(util.ISO8601),
		},
	}
}

// persistCommits persists n commit events, flushes them to disk, and returns
// the sequence number of the last one.
func persistCommits(t *testing.T, dp *diskpersist.DiskPersistence, n int) int64 {
	t.Helper()
	c := testCid(t)
	var last int64
	for range n {
		evt := newCommit(c)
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
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "relay.sqlite") + "?_busy_timeout=10000&_journal_mode=WAL"))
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

	// running is the persister not yet shut down, if any. Registered before
	// the first one starts, so a run that fails partway still stops it.
	var running *diskpersist.DiskPersistence
	shutdown := func(ctx context.Context) error {
		if running == nil {
			return nil
		}
		dp := running
		running = nil
		return dp.Shutdown(ctx)
	}
	t.Cleanup(func() {
		// t.Context() is already canceled when cleanup functions run.
		if err := shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})
	for _, n := range runs {
		if err := shutdown(t.Context()); err != nil {
			t.Fatalf("Shutdown: %v", err)
		}
		running = start()
		persistCommits(t, running, n)
	}
	dp := running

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

// The cases above are the alignments known to lose events. This runs
// Subscribe with the cursor and the end of the log on every position in a
// log file, so a combination nobody has named fails too.
func TestSubscribeAtEveryCursorAndLogLength(t *testing.T) {
	// Lengths from just before one roll to just after the next put the end
	// of the replay on every position in a file. Cursors reaching back more
	// than one whole file put its start on every position.
	for events := 19; events <= 31; events++ {
		// With no restart the log rolls after every testEventsPerFile events.
		wantStarts := []int64{0}
		for start := testEventsPerFile + 1; start <= events+1; start += testEventsPerFile {
			wantStarts = append(wantStarts, int64(start))
		}
		for since := int64(events - 12); since <= int64(events); since++ {
			t.Run(fmt.Sprintf("events=%d/since=%d", events, since), func(t *testing.T) {
				dp := newPersister(t, []int{events}, wantStarts)
				got, last := subscribeAndFollow(t, dp, since)
				if want := seqRange(since+1, last); !slices.Equal(got, want) {
					t.Errorf("Subscribe(since=%d) over %d events delivered seqs %v, want every seq from %d through %d once, in order",
						since, events, got, since+1, last)
				}
			})
		}
	}
}

// The tests above hold live events back until a replay is over, to pin where
// Subscribe hands over. Here subscribers come and go while the log is written
// and rolled under them with nothing held back. Whatever the timing, each
// must get every seq after its cursor exactly once.
func TestSubscribeWhileLogIsWritten(t *testing.T) {
	const (
		subscribers = 8
		cycles      = 40
		// More than the furthest a cursor is placed behind the newest event,
		// so every subscription runs on into events written after it began.
		followEvents = 40
		maxBehind    = 25
	)
	dp := newPersister(t, []int{25, 28}, []int64{0, 11, 21, 36, 46})
	em := NewEventManager(dp)
	ctx, cancel := context.WithTimeout(t.Context(), 3*testTimeout)
	defer cancel()

	// One writer, so events are persisted in seq order. It writes one event
	// each time a subscriber asks, and a subscriber asks while it waits for
	// its next event, so the log grows only while someone is following it.
	var newest atomic.Int64
	newest.Store(53)
	writes := make(chan struct{})
	stopWriter := make(chan struct{})
	writerErr := make(chan error, 1)
	c := testCid(t)
	go func() {
		for {
			select {
			case <-stopWriter:
				writerErr <- nil
				return
			case <-writes:
			}
			evt := newCommit(c)
			if err := dp.Persist(ctx, evt); err != nil {
				writerErr <- fmt.Errorf("Persist: %w", err)
				return
			}
			if err := dp.Flush(ctx); err != nil {
				writerErr <- fmt.Errorf("Flush: %w", err)
				return
			}
			newest.Store(evt.Sequence())
		}
	}()

	follow := func(since int64) error {
		var firstLive atomic.Int64
		out, unsubscribe, err := em.Subscribe(ctx, "subscribe-while-written-test", func(evt *stream.XRPCStreamEvent) bool {
			firstLive.CompareAndSwap(0, evt.Sequence())
			return true
		}, &since)
		if err != nil {
			return fmt.Errorf("Subscribe(since=%d): %w", since, err)
		}
		defer func() {
			unsubscribe()
			// Subscribe's goroutine closes out as it exits. Wait for that on
			// a clock of its own: ctx may be what ended the loop below.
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
		for next := since + 1; ; {
			if liveSeq := firstLive.Load(); liveSeq > 0 && next > since+followEvents && next > liveSeq+1 {
				break
			}
			select {
			case evt, open := <-out:
				if !open {
					return fmt.Errorf("Subscribe(since=%d) closed its channel before seq %d", since, next)
				}
				if got := evt.Sequence(); got != next {
					return fmt.Errorf("Subscribe(since=%d) delivered seq %d, want %d", since, got, next)
				}
				next++
			case writes <- struct{}{}:
			case <-ctx.Done():
				return fmt.Errorf("Subscribe(since=%d) had not delivered seq %d (firstLive=%d) when the test timed out", since, next, firstLive.Load())
			}
		}
		return nil
	}

	var wg sync.WaitGroup
	for range subscribers {
		wg.Go(func() {
			for range cycles {
				since := newest.Load() - rand.Int64N(maxBehind+1)
				if err := follow(since); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	close(stopWriter)
	if err := <-writerErr; err != nil {
		t.Errorf("writer: %v", err)
	}
}

// flushLog writes a whole batch to disk and then broadcasts each event in it
// under dp.lk. If Playback returned before that broadcast finished, Subscribe
// could register mid-batch and deliver the tail of the batch a second time,
// moving the sequence number backward. This flushes multi-event batches across
// background live subscribers while cursor subscribers attach concurrently.
func TestSubscribeWhileBatchesAreFlushed(t *testing.T) {
	const (
		eventsPerFile = 500
		batchSize     = 100
		bgSubscribers = 16
		subscribers   = 4
		cycles        = 25
		followEvents  = 250
		maxBehind     = 80
	)
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "relay.sqlite") + "?_busy_timeout=10000&_journal_mode=WAL"))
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
		opts.EventsPerFile = eventsPerFile
		dp, err := diskpersist.NewDiskPersistence(dir, "", db, opts)
		if err != nil {
			t.Fatalf("NewDiskPersistence: %v", err)
		}
		dp.SetUidSource(fixedUID(123))
		return dp
	}

	// Start over a file reopened across a restart and still open.
	var running *diskpersist.DiskPersistence
	shutdown := func(ctx context.Context) error {
		if running == nil {
			return nil
		}
		dp := running
		running = nil
		return dp.Shutdown(ctx)
	}
	t.Cleanup(func() {
		if err := shutdown(context.Background()); err != nil {
			t.Errorf("Shutdown: %v", err)
		}
	})
	running = start()
	persistCommits(t, running, 750)
	if err := shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	running = start()
	dp := running
	last := persistCommits(t, dp, 300) // evts-501 holds 501..1050 (> eventsPerFile), still open

	em := NewEventManager(dp)
	ctx, cancel := context.WithTimeout(t.Context(), 3*testTimeout)
	defer cancel()

	// Background subscribers widen flushLog's broadcast loop so Subscribe
	// frequently lands in the middle of a batch broadcast.
	var bgWg sync.WaitGroup
	bgUnsubs := make([]func(), 0, bgSubscribers)
	for i := range bgSubscribers {
		ch, unsub, err := em.Subscribe(ctx, fmt.Sprintf("batch-bg-%d", i), nil, nil)
		if err != nil {
			t.Fatalf("background Subscribe %d: %v", i, err)
		}
		bgUnsubs = append(bgUnsubs, unsub)
		bgWg.Go(func() {
			for range ch {
			}
		})
	}
	defer func() {
		for _, unsub := range bgUnsubs {
			unsub()
		}
		bgWg.Wait()
	}()

	var newest atomic.Int64
	newest.Store(last)
	writes := make(chan struct{})
	stopWriter := make(chan struct{})
	writerErr := make(chan error, 1)
	c := testCid(t)
	go func() {
		for {
			select {
			case <-stopWriter:
				writerErr <- nil
				return
			case <-writes:
			}
			var seq int64
			for range batchSize {
				evt := newCommit(c)
				if err := dp.Persist(ctx, evt); err != nil {
					writerErr <- fmt.Errorf("Persist: %w", err)
					return
				}
				seq = evt.Sequence()
			}
			if err := dp.Flush(ctx); err != nil {
				writerErr <- fmt.Errorf("Flush: %w", err)
				return
			}
			newest.Store(seq)
		}
	}()

	follow := func(since int64) error {
		// Track the first live broadcast sequence so each cycle guarantees it
		// crossed the replay-to-live handoff and verified a subsequent batch.
		var firstLive atomic.Int64
		out, unsubscribe, err := em.Subscribe(ctx, "subscribe-batch-test", func(evt *stream.XRPCStreamEvent) bool {
			firstLive.CompareAndSwap(0, evt.Sequence())
			return true
		}, &since)
		if err != nil {
			return fmt.Errorf("Subscribe(since=%d): %w", since, err)
		}
		defer func() {
			unsubscribe()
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
		for next := since + 1; ; {
			if liveSeq := firstLive.Load(); liveSeq > 0 && next > since+followEvents && next > liveSeq+batchSize {
				break
			}
			select {
			case evt, open := <-out:
				if !open {
					return fmt.Errorf("Subscribe(since=%d) closed its channel before seq %d", since, next)
				}
				if got := evt.Sequence(); got != next {
					return fmt.Errorf("Subscribe(since=%d) delivered seq %d, want %d", since, got, next)
				}
				next++
			case writes <- struct{}{}:
			case <-ctx.Done():
				return fmt.Errorf("Subscribe(since=%d) had not delivered seq %d (firstLive=%d) when the test timed out", since, next, firstLive.Load())
			}
		}
		return nil
	}

	var wg sync.WaitGroup
	for range subscribers {
		wg.Go(func() {
			for range cycles {
				since := newest.Load() - rand.Int64N(maxBehind+1)
				if err := follow(since); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
	close(stopWriter)
	if err := <-writerErr; err != nil {
		t.Errorf("writer: %v", err)
	}
}
