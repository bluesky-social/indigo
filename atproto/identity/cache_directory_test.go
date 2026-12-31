package identity

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bluesky-social/indigo/atproto/syntax"

	"github.com/stretchr/testify/assert"
)

var slowIdentity = Identity{DID: "did:plc:abc111", Handle: "handle.example.com"}

// Answers after a delay, unless the context ends first.
type slowDirectory struct {
	Directory
	delay time.Duration
}

func (d slowDirectory) LookupDID(ctx context.Context, _ syntax.DID) (*Identity, error) {
	select {
	case <-time.After(d.delay):
		return &slowIdentity, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (d slowDirectory) LookupHandle(ctx context.Context, _ syntax.Handle) (*Identity, error) {
	return d.LookupDID(ctx, slowIdentity.DID)
}

// Starts a request, and returns once it is waiting for the lookup.
func startRequest(ctx context.Context, request func(context.Context) error) <-chan error {
	res := make(chan error, 1)
	go func() { res <- request(ctx) }()
	synctest.Wait()
	return res
}

func TestCacheDirectoryCoalescedRequests(t *testing.T) {
	for name, request := range map[string]func(*CacheDirectory, context.Context) error{
		"DID": func(d *CacheDirectory, ctx context.Context) error {
			_, err := d.LookupDID(ctx, slowIdentity.DID)
			return err
		},
		"handle": func(d *CacheDirectory, ctx context.Context) error {
			_, err := d.ResolveHandle(ctx, slowIdentity.Handle)
			return err
		},
	} {
		// The hit TTL is zero because the cache would otherwise start a goroutine that never ends, which synctest doesn't allow.
		t.Run(name+": first request is canceled", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := NewCacheDirectory(slowDirectory{delay: time.Second}, 10, 0, time.Minute, time.Minute)
				lookup := func(ctx context.Context) error { return request(d, ctx) }

				firstCtx, cancelFirst := context.WithCancel(t.Context())
				first := startRequest(firstCtx, lookup)
				second := startRequest(t.Context(), lookup)

				cancelFirst()
				assert.ErrorIs(t, <-first, context.Canceled)
				assert.NoError(t, <-second)
			})
		})
		t.Run(name+": lookup never ends", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := NewCacheDirectory(slowDirectory{delay: 24 * time.Hour}, 10, 0, time.Minute, time.Minute)
				lookup := func(ctx context.Context) error { return request(d, ctx) }

				start := time.Now()
				first := startRequest(t.Context(), lookup)
				second := startRequest(t.Context(), lookup)

				assert.ErrorIs(t, <-first, context.DeadlineExceeded)
				assert.ErrorIs(t, <-second, context.DeadlineExceeded)
				assert.Equal(t, DefaultCacheLookupTimeout, time.Since(start))
			})
		})
	}
}
