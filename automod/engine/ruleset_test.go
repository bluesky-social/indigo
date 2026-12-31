package engine

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/bluesky-social/indigo/atproto/atclient"
	"github.com/bluesky-social/indigo/atproto/atdata"
	"github.com/bluesky-social/indigo/atproto/identity"
	lexutil "github.com/bluesky-social/indigo/lex/util"
	"github.com/ipfs/go-cid"
	"github.com/multiformats/go-multihash"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBlobRuleEligibility(t *testing.T) {
	blob := func(mimeType string) atdata.Blob {
		ref, err := (cid.Prefix{Version: 1, Codec: cid.Raw, MhType: multihash.SHA2_256, MhLength: -1}).Sum([]byte(mimeType))
		require.NoError(t, err)
		return atdata.Blob{Ref: atdata.CIDLink(ref), MimeType: mimeType, Size: 1}
	}
	image, failed, other := blob("image/png"), blob("image/jpeg"), blob("application/zip")
	for _, tc := range []struct {
		name      string
		files     []any
		generic   bool
		downloads int32
		images    int32
		failures  float64
	}{
		{"excluded references", []any{other, other, blob("text/plain; charset=utf-8")}, false, 0, 0, 0},
		{"uncertain declarations", []any{blob(""), blob("unknown"), blob("*/*"), blob("bad type/pdf"), blob("Image/PNG")}, false, 5, 0, 0},
		{"unknown placeholders", []any{blob("unknown/unknown"), blob("application/unknown"), blob("video/*")}, false, 3, 0, 0},
		{"generic rule needs every file", []any{other, image}, true, 2, 1, 0},
		{"failed sibling before repeated images", []any{failed, other, image, image}, false, 3, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var downloads, images, generic atomic.Int32
			pds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/xrpc/com.atproto.sync.getBlob", r.URL.Path)
				downloads.Add(1)
				if r.URL.Query().Get("cid") == cid.Cid(failed.Ref).String() {
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				_, _ = io.WriteString(w, "x")
			}))
			defer pds.Close()

			eng := EngineTestFixture()
			eng.BlobClient = pds.Client()
			eng.BskyClient = atclient.NewAPIClient(pds.URL)
			// Force the failed request to finish before its successful siblings start.
			eng.Config.BlobProcessingConcurrency = 1
			eng.Rules.ImageBlobRules = []BlobRuleFunc{func(_ *RecordContext, b lexutil.LexBlob, data []byte) error {
				assert.Equal(t, lexutil.LexLink(image.Ref), b.Ref)
				assert.Equal(t, "x", string(data))
				images.Add(1)
				return nil
			}}
			if tc.generic {
				eng.Rules.BlobRules = []BlobRuleFunc{func(_ *RecordContext, _ lexutil.LexBlob, data []byte) error {
					assert.Equal(t, "x", string(data))
					generic.Add(1)
					return nil
				}}
			}
			meta := AccountMeta{Identity: &identity.Identity{DID: "did:example:subject", Services: map[string]identity.ServiceEndpoint{"atproto_pds": {URL: pds.URL}}}}
			record, err := atdata.MarshalCBOR(map[string]any{"$type": "com.example.files", "files": tc.files})
			require.NoError(t, err)
			c := NewRecordContext(t.Context(), &eng, meta, RecordOp{Action: UpdateOp, Collection: "com.example.files", RecordCBOR: record})
			var before, after dto.Metric
			counter := blobDownloadCount.WithLabelValues("429")
			require.NoError(t, counter.Write(&before))
			require.NoError(t, eng.Rules.CallRecordRules(&c))
			require.NoError(t, counter.Write(&after))
			assert.Equal(t, tc.failures, after.GetCounter().GetValue()-before.GetCounter().GetValue())
			assert.Equal(t, tc.downloads, downloads.Load())
			assert.Equal(t, tc.images, images.Load())
			if tc.generic {
				assert.Equal(t, tc.downloads, generic.Load())
			}
		})
	}
}
