package diskpersist

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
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
	// eventsPerFile is small unless a test sets it, to keep the logs small.
	eventsPerFile int64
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
	return &relayLog{dir: dir, db: db, eventsPerFile: testEventsPerFile}
}

// start opens a persister over the log, as a relay process does when it
// starts. The caller shuts it down.
func (l *relayLog) start(t *testing.T) *DiskPersistence {
	t.Helper()
	opts := DefaultDiskPersistOptions()
	opts.EventsPerFile = l.eventsPerFile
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

// cursorCase is a subscriber cursor: the seq of the last event it received.
type cursorCase struct {
	name  string
	since int64
}

// checkPlayback verifies that every cursor is played forward to the newest
// event on disk with nothing skipped.
func checkPlayback(t *testing.T, dp *DiskPersistence, newest int64, cursors []cursorCase) {
	t.Helper()
	for _, tt := range cursors {
		t.Run(tt.name, func(t *testing.T) {
			got := playbackSeqs(t, dp, tt.since)
			want := seqRange(tt.since+1, newest)
			if !slices.Equal(got, want) {
				t.Errorf("Playback(since=%d) delivered %s, want %s",
					tt.since, describeSeqs(got), describeSeqs(want))
			}
		})
	}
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

	checkPlayback(t, dp, 53, []cursorCase{
		{"cursor in the full file before it", 15},
		{"cursor inside the file open across the restart", 23},
		// Where a subscriber's second playback pass starts once its first
		// pass has ended at this file.
		{"cursor at the last event of that file", 35},
		{"cursor at the first event of that file", 21},
		{"cursor at the first event of the file after it", 36},
		{"cursor at the newest event", 53},
	})
}

// A cursor names the last event its subscriber received, so it can be the
// first or the last event of a log file. On the last event nothing in that
// file follows it, and playback must still move on to the files after it.
// On the first event playback must start in that file, not the one before.
func TestPlaybackFromCursorAtFileBoundary(t *testing.T) {
	log := newRelayLog(t)

	// Seqs 1 through 28: two full files, then 21 through 28 in the open file.
	dp := log.start(t)
	t.Cleanup(func() { dp.Shutdown(context.Background()) })
	persistCommits(t, dp, 28)

	wantStarts := []int64{0, 11, 21}
	if got := log.fileStarts(t); !slices.Equal(got, wantStarts) {
		t.Fatalf("log file starts = %v, want %v", got, wantStarts)
	}

	checkPlayback(t, dp, 28, []cursorCase{
		{"cursor at the last event of a full file", 20},
		{"cursor at the first event of a file", 11},
		{"cursor at the first event of the newest file", 21},
		// The first file is recorded as starting at seq 0 while its first
		// event has seq InitialSeq, so it too measures as more than full.
		{"cursor inside the first file", 5},
		{"cursor at the last event of the first file", 10},
		{"cursor at the newest event", 28},
		{"no cursor", 0},
	})
}

// The cases above name the cursors known to have gone wrong. This sweeps
// every cursor over several log layouts, so a boundary nobody has named yet
// fails here.
func TestPlaybackFromEveryCursor(t *testing.T) {
	layouts := []struct {
		name string
		// runs is the number of events each relay process persists before
		// it is shut down; the last one keeps running.
		runs       []int
		wantStarts []int64
	}{
		{"no restart", []int{28}, []int64{0, 11, 21}},
		{"newest file still empty after a roll", []int{20}, []int64{0, 11, 21}},
		{"restart inside a file", []int{25, 28}, []int64{0, 11, 21, 36, 46}},
		{"restart right after a roll", []int{20, 15}, []int64{0, 11, 21, 31}},
		{"two restarts inside one file", []int{25, 3, 28}, []int64{0, 11, 21, 39, 49}},
	}
	for _, layout := range layouts {
		t.Run(layout.name, func(t *testing.T) {
			log := newRelayLog(t)
			var dp *DiskPersistence
			var newest int64
			for i, n := range layout.runs {
				if i > 0 {
					if err := dp.Shutdown(t.Context()); err != nil {
						t.Fatalf("Shutdown: %v", err)
					}
				}
				dp = log.start(t)
				persistCommits(t, dp, n)
				newest += int64(n)
			}
			t.Cleanup(func() { dp.Shutdown(context.Background()) })

			if got := log.fileStarts(t); !slices.Equal(got, layout.wantStarts) {
				t.Fatalf("log file starts = %v, want %v", got, layout.wantStarts)
			}

			for since := int64(0); since <= newest; since++ {
				got := playbackSeqs(t, dp, since)
				want := seqRange(since+1, newest)
				if !slices.Equal(got, want) {
					t.Errorf("Playback(since=%d) delivered %s, want %s",
						since, describeSeqs(got), describeSeqs(want))
				}
			}
		})
	}
}

// The tests above shrink EventsPerFile to keep their logs small. This repeats
// the restart with the default, the size a relay runs with.
func TestPlaybackAcrossRestartAtDefaultEventsPerFile(t *testing.T) {
	log := newRelayLog(t)
	log.eventsPerFile = DefaultDiskPersistOptions().EventsPerFile
	if log.eventsPerFile != 10_000 {
		t.Fatalf("default EventsPerFile = %d, want 10000: the numbers below assume it", log.eventsPerFile)
	}

	// Seqs 1 through 25,000, a restart, then 25,001 through 53,000. The file
	// starting at 20,001 was open across the restart and holds 15,000 events.
	dp := log.start(t)
	persistCommits(t, dp, 25_000)
	if err := dp.Shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	dp = log.start(t)
	t.Cleanup(func() { dp.Shutdown(context.Background()) })
	persistCommits(t, dp, 28_000)

	wantStarts := []int64{0, 10_001, 20_001, 35_001, 45_001}
	if got := log.fileStarts(t); !slices.Equal(got, wantStarts) {
		t.Fatalf("log file starts = %v, want %v", got, wantStarts)
	}

	checkPlayback(t, dp, 53_000, []cursorCase{
		{"cursor in the full file before it", 15_000},
		{"cursor inside the file open across the restart", 23_000},
		{"cursor at the last event of that file", 35_000},
		{"cursor at the first event of the file after it", 35_001},
	})
}

// Playback opens every log file it reads and has to close each one. With the
// collector off nothing else closes a forgotten file, so a leak shows as more
// open files after a playback than before it.
func TestPlaybackClosesLogFiles(t *testing.T) {
	const openFilesDir = "/dev/fd"
	openFiles := func() int {
		t.Helper()
		entries, err := os.ReadDir(openFilesDir)
		if err != nil {
			t.Fatalf("counting open files: %v", err)
		}
		return len(entries)
	}
	if _, err := os.ReadDir(openFilesDir); err != nil {
		t.Skipf("cannot count open files on this system: %v", err)
	}

	log := newRelayLog(t)
	dp := log.start(t)
	t.Cleanup(func() { dp.Shutdown(context.Background()) })
	persistCommits(t, dp, 53)

	// A query first, so the database has opened what it keeps open.
	if got, want := len(log.fileStarts(t)), 6; got != want {
		t.Fatalf("log has %d files, want %d", got, want)
	}

	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	before := openFiles()
	playbackSeqs(t, dp, 5)
	if after := openFiles(); after != before {
		t.Errorf("open files after Playback(since=5) = %d, want %d, as before it", after, before)
	}
}

// After a restart the reopened file measures as full while it is still open,
// so playback takes another pass from that file's last event. If the writer
// appends to that file and rolls between the passes, the next pass must still
// read what was appended, not start at the file after it.
func TestPlaybackWhenOpenFileRollsBetweenPasses(t *testing.T) {
	log := newRelayLog(t)

	// Seqs 1 through 25: two full files, then 21 through 25 in the open file.
	dp := log.start(t)
	persistCommits(t, dp, 25)
	if err := dp.Shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	// Seqs 26 through 32 go to the reopened file, which then holds 21
	// through 32: more than EventsPerFile, though it is still open.
	dp = log.start(t)
	t.Cleanup(func() { dp.Shutdown(context.Background()) })
	persistCommits(t, dp, 7)

	wantStarts := []int64{0, 11, 21}
	if got := log.fileStarts(t); !slices.Equal(got, wantStarts) {
		t.Fatalf("log file starts = %v, want %v", got, wantStarts)
	}

	// After the first pass, 33 through 35 go to the open file, which is then
	// rolled, and 36 through 37 go to the next one.
	passes := 0
	dp.afterPlaybackPass = func() {
		passes++
		if passes == 1 {
			persistCommits(t, dp, 5)
		}
	}

	got := playbackSeqs(t, dp, 23)
	if passes == 0 {
		t.Fatalf("Playback(since=23) took one pass; the test needs a second")
	}
	wantStarts = []int64{0, 11, 21, 36}
	if starts := log.fileStarts(t); !slices.Equal(starts, wantStarts) {
		t.Fatalf("log file starts after playback = %v, want %v", starts, wantStarts)
	}
	if want := seqRange(24, 37); !slices.Equal(got, want) {
		t.Errorf("Playback(since=23) delivered %v, want %v", got, want)
	}
}
