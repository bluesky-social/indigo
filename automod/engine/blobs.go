package engine

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/bluesky-social/indigo/atproto/atdata"
	lexutil "github.com/bluesky-social/indigo/lex/util"
	"github.com/bluesky-social/indigo/util/ssrf"

	"github.com/earthboundkid/versioninfo/v2"
)

// Parses out any blobs from the enclosed record.
//
// NOTE: for consistency with other RecordContext methods, which don't usually return errors, maybe the error-returning version of this function should be a helper function, or defined on RecordOp, and the RecordContext version should return an empty array on error?
func (c *RecordContext) Blobs() ([]lexutil.LexBlob, error) {

	if c.RecordOp.Action == DeleteOp {
		return []lexutil.LexBlob{}, nil
	}

	rec, err := atdata.UnmarshalCBOR(c.RecordOp.RecordCBOR)
	if err != nil {
		return nil, fmt.Errorf("parsing generic record CBOR: %v", err)
	}
	blobs := atdata.ExtractBlobs(rec)

	// convert from atdata.Blob to lexutil.LexBlob; plan is to merge these types eventually
	var out []lexutil.LexBlob
	for _, b := range blobs {
		lb := lexutil.LexBlob{
			Ref:      lexutil.LexLink(b.Ref),
			MimeType: b.MimeType,
			Size:     b.Size,
		}
		out = append(out, lb)
	}
	return out, nil
}

func (c *RecordContext) fetchBlob(blob lexutil.LexBlob) ([]byte, error) {

	start := time.Now()
	defer func() {
		duration := time.Since(start)
		blobDownloadDuration.Observe(duration.Seconds())
	}()

	var blobBytes []byte

	// TODO: potential security issue here with malformed or "localhost" PDS endpoint
	pdsEndpoint := c.Account.Identity.PDSEndpoint()
	xrpcURL := fmt.Sprintf("%s/xrpc/com.atproto.sync.getBlob?did=%s&cid=%s", pdsEndpoint, c.Account.Identity.DID, blob.Ref)

	req, err := http.NewRequest("GET", xrpcURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "indigo-automod/"+versioninfo.Short())
	// only attach ratelimit bypass header for bsky-hosted PDS fleet
	if c.engine.BskyClient.Headers != nil && req.URL.Scheme == "https" && strings.HasSuffix(req.URL.Hostname(), ".bsky.network") {
		if val := c.engine.BskyClient.Headers.Get("x-ratelimit-bypass"); val != "" {
			req.Header.Set("x-ratelimit-bypass", val)
		}
	}

	client := c.engine.BlobClient
	if client == nil {
		client = &http.Client{
			Timeout:   90 * time.Second,
			Transport: ssrf.PublicOnlyTransport(),
		}
	}
	if req.Header.Get("x-ratelimit-bypass") != "" {
		client = dropHeaderOnCrossOriginRedirect(client, "x-ratelimit-bypass")
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	blobDownloadCount.WithLabelValues(fmt.Sprint(resp.StatusCode)).Inc()
	if resp.StatusCode != 200 {
		io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("failed to fetch blob from PDS. did=%s cid=%s statusCode=%d", c.Account.Identity.DID, blob.Ref, resp.StatusCode)
	}

	blobBytes, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	return blobBytes, nil
}

// dropHeaderOnCrossOriginRedirect returns a copy of client that removes header
// from every redirect to a scheme or host other than the initial request's. A
// PDS with an S3 blobstore answers getBlob with a redirect to a presigned
// object storage URL. net/http copies custom headers from the initial request
// to every hop, and on a host change removes only its own credential headers
// (Authorization, Cookie, ...). Comparing with the initial request rather than
// the previous hop keeps the header off later hops on the new host too.
func dropHeaderOnCrossOriginRedirect(client *http.Client, header string) *http.Client {
	next := client.CheckRedirect
	wrapped := *client
	wrapped.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if initial := via[0].URL; req.URL.Scheme != initial.Scheme || req.URL.Host != initial.Host {
			req.Header.Del(header)
		}
		if next != nil {
			return next(req, via)
		}
		// net/http's default policy, which applies when CheckRedirect is nil
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &wrapped
}
