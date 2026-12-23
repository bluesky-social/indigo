package diskpersist

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/cmd/relay/stream"
	lexutil "github.com/bluesky-social/indigo/lex/util"
	"github.com/bluesky-social/indigo/util"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const (
	testDID           = "did:example:123"
	testEventsPerFile = 10
)

// fixedUID resolves every DID to the same user ID.
type fixedUID uint64

func (u fixedUID) DidToUid(context.Context, string) (uint64, error) {
	return uint64(u), nil
}

// relayLog is an event log on disk that outlives the persister writing to
// it, so a test can shut the persister down and start another over the same
// files, as a relay restart does.
type relayLog struct {
	dir string
	db  *gorm.DB
}

func newRelayLog(t *testing.T) *relayLog {
	t.Helper()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "relay.sqlite")))
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB: %v", err)
	}
	// Shutdown leaves the database open, and cleanups run last in, first
	// out: this one runs after any persister a test shuts down in its own
	// cleanup and before the temporary directory is removed.
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("closing SQLite database: %v", err)
		}
	})
	return &relayLog{dir: dir, db: db}
}

// start opens a persister over the log, as a relay process does when it
// starts. The caller shuts it down.
func (l *relayLog) start(t *testing.T) *DiskPersistence {
	t.Helper()
	opts := DefaultDiskPersistOptions()
	opts.EventsPerFile = testEventsPerFile
	dp, err := NewDiskPersistence(l.dir, "", l.db, opts)
	if err != nil {
		t.Fatalf("NewDiskPersistence: %v", err)
	}
	dp.SetUidSource(fixedUID(123))
	return dp
}

// fileStarts returns the first sequence number recorded for each log file,
// oldest file first.
func (l *relayLog) fileStarts(t *testing.T) []int64 {
	t.Helper()
	var starts []int64
	if err := l.db.Model(&LogFileRef{}).Order("seq_start asc").Pluck("seq_start", &starts).Error; err != nil {
		t.Fatalf("listing log files: %v", err)
	}
	return starts
}

// persistCommits persists n commit events and flushes them to disk.
func persistCommits(t *testing.T, dp *DiskPersistence, n int) {
	t.Helper()
	for range n {
		evt := &stream.XRPCStreamEvent{
			RepoCommit: &atproto.SyncSubscribeRepos_Commit{
				Repo:   testDID,
				Commit: lexutil.LexLink(testCid()),
				Time:   time.Now().Format(util.ISO8601),
			},
		}
		if err := dp.Persist(t.Context(), evt); err != nil {
			t.Fatalf("Persist: %v", err)
		}
	}
	if err := dp.Flush(t.Context()); err != nil {
		t.Fatalf("Flush: %v", err)
	}
}

// playbackSeqs returns the sequence numbers Playback delivers for a cursor.
func playbackSeqs(t *testing.T, dp *DiskPersistence, since int64) []int64 {
	t.Helper()
	var seqs []int64
	err := dp.Playback(t.Context(), since, func(evt *stream.XRPCStreamEvent) error {
		seqs = append(seqs, evt.RepoCommit.Seq)
		return nil
	})
	if err != nil {
		t.Fatalf("Playback(since=%d): %v", since, err)
	}
	return seqs
}

// seqRange returns first through last inclusive.
func seqRange(first, last int64) []int64 {
	seqs := make([]int64, 0, last-first+1)
	for seq := first; seq <= last; seq++ {
		seqs = append(seqs, seq)
	}
	return seqs
}

// describeSeqs summarizes a run of sequence numbers for a failure message.
func describeSeqs(seqs []int64) string {
	if len(seqs) == 0 {
		return "no events"
	}
	return fmt.Sprintf("%d events, seqs %d through %d", len(seqs), seqs[0], seqs[len(seqs)-1])
}

// After a restart the persister reopens its newest log file and appends to
// it, so that file ends up holding more than EventsPerFile events. A cursor
// inside that file must still be played forward through every later file.
func TestPlaybackFromCursorInFileOpenAcrossRestart(t *testing.T) {
	log := newRelayLog(t)

	// Seqs 1 through 25: two full files, then 21 through 25 in the open file.
	dp := log.start(t)
	persistCommits(t, dp, 25)
	if err := dp.Shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	// Seqs 26 through 53. The reopened file takes ten more events before it
	// is rolled, so it holds 21 through 35.
	dp = log.start(t)
	t.Cleanup(func() { dp.Shutdown(context.Background()) })
	persistCommits(t, dp, 28)

	wantStarts := []int64{0, 11, 21, 36, 46}
	if got := log.fileStarts(t); !slices.Equal(got, wantStarts) {
		t.Fatalf("log file starts = %v, want %v", got, wantStarts)
	}

	tests := []struct {
		name  string
		since int64
	}{
		{"cursor in the full file before it", 15},
		{"cursor inside the file open across the restart", 23},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := playbackSeqs(t, dp, tt.since)
			want := seqRange(tt.since+1, 53)
			if !slices.Equal(got, want) {
				t.Errorf("Playback(since=%d) delivered %s, want %s",
					tt.since, describeSeqs(got), describeSeqs(want))
			}
		})
	}
}

// A cursor names the last event its subscriber received, so it can be the
// last event of a log file. Nothing in that file follows it, and playback
// must still move on to the files after it.
func TestPlaybackFromCursorAtLastEventOfFile(t *testing.T) {
	log := newRelayLog(t)

	// Seqs 1 through 28: two full files, then 21 through 28 in the open file.
	dp := log.start(t)
	t.Cleanup(func() { dp.Shutdown(context.Background()) })
	persistCommits(t, dp, 28)

	wantStarts := []int64{0, 11, 21}
	if got := log.fileStarts(t); !slices.Equal(got, wantStarts) {
		t.Fatalf("log file starts = %v, want %v", got, wantStarts)
	}

	const since = 20
	got := playbackSeqs(t, dp, since)
	want := seqRange(since+1, 28)
	if !slices.Equal(got, want) {
		t.Errorf("Playback(since=%d) delivered %s, want %s",
			since, describeSeqs(got), describeSeqs(want))
	}
}
