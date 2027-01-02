package relay

import (
	"context"
	"testing"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	"github.com/bluesky-social/indigo/atproto/syntax"
	"github.com/bluesky-social/indigo/cmd/relay/relay/models"

	"github.com/stretchr/testify/assert"
)

func TestVerifyRepoCommitRejectsNilOpCID(t *testing.T) {
	did := syntax.DID("did:plc:x64fzk6e3ij3pofubfwc5na7")
	r, _, _ := testRelayWithAccount(t, did, models.AccountStatusActive)

	for _, action := range []string{"create", "update"} {
		evt := &comatproto.SyncSubscribeRepos_Commit{
			Repo: did.String(),
			Rev:  "3n63lonlqle22",
			Ops: []*comatproto.SyncSubscribeRepos_RepoOp{
				{Action: action, Path: "app.bsky.actor.profile/self", Cid: nil},
			},
		}
		_, err := r.VerifyRepoCommit(context.Background(), evt, nil, nil, "pds.example.com")
		if assert.Error(t, err, action) {
			assert.Contains(t, err.Error(), "missing required cid", action)
		}
	}
}
