package syntax

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestJSONEncoding(t *testing.T) {
	assert := assert.New(t)

	type AllTogether struct {
		Handle   Handle       `json:"handle"`
		ATURI    ATURI        `json:"aturi"`
		DID      DID          `json:"did"`
		Atid     AtIdentifier `json:"atid"`
		RKey     RecordKey    `json:"rkey"`
		CID      CID          `json:"cid"`
		Datetime Datetime     `json:"datetime"`
		Language Language     `json:"language"`
		SpaceURI SpaceURI     `json:"spaceuri"`
		SpaceRef SpaceRef     `json:"spaceref"`
		URI      URI          `json:"uri"`
		TID      TID          `json:"tid"`
		Col      *NSID        `json:"col"` // demonstrating a pointer
	}
	fullJSON := `{
		"handle": "handle.example.com",
		"aturi": "at://handle.example.com/not.atproto.thing/abc123",
		"did": "did:abc:123",
		"atid": "did:abc:123",
		"rkey": "abc123",
		"cid": "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi",
		"datetime": "2026-12-18T03:24:13.296Z",
		"language": "pt-BR",
		"spaceuri": "at:space/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.space/one/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.record/valid",
		"spaceref": "at:space/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.space/one",
		"uri": "https://example.com",
		"tid": "3n4w26x4itv22",
		"col": "not.atproto.thing"
	}`
	assert.Equal(json.Valid([]byte(fullJSON)), true)

	handle, err := ParseHandle("handle.example.com")
	assert.NoError(err)
	aturi, err := ParseATURI("at://handle.example.com/not.atproto.thing/abc123")
	assert.NoError(err)
	did, err := ParseDID("did:abc:123")
	assert.NoError(err)
	atid, err := ParseAtIdentifier("did:abc:123")
	assert.NoError(err)
	rkey, err := ParseRecordKey("abc123")
	assert.NoError(err)
	cid, err := ParseCID("bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi")
	assert.NoError(err)
	datetime, err := ParseDatetime("2026-12-18T03:24:13.296Z")
	assert.NoError(err)
	language, err := ParseLanguage("pt-BR")
	assert.NoError(err)
	spaceuri, err := ParseSpaceURI("at:space/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.space/one/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.record/valid")
	assert.NoError(err)
	spaceref, err := ParseSpaceRef("at:space/did:plc:735r43lcgemuv2woqpvx3lso/dev.atbin.space/one")
	assert.NoError(err)
	uri, err := ParseURI("https://example.com")
	assert.NoError(err)
	tid, err := ParseTID("3n4w26x4itv22")
	assert.NoError(err)
	col, err := ParseNSID("not.atproto.thing")
	assert.NoError(err)

	fullStruct := AllTogether{
		Handle:   handle,
		ATURI:    aturi,
		DID:      did,
		Atid:     atid,
		RKey:     rkey,
		CID:      cid,
		Datetime: datetime,
		Language: language,
		SpaceURI: spaceuri,
		SpaceRef: spaceref,
		URI:      uri,
		TID:      tid,
		Col:      &col,
	}

	_, err = json.Marshal(fullStruct)
	assert.NoError(err)

	var parseStruct AllTogether
	err = json.Unmarshal([]byte(fullJSON), &parseStruct)
	assert.NoError(err)
	assert.Equal(fullStruct, parseStruct)

	badJSON := `{"handle": 12343}`
	err = json.Unmarshal([]byte(badJSON), &parseStruct)
	assert.Error(err)

	wrongJSON := `{"handle": "asdf"}`
	err = json.Unmarshal([]byte(wrongJSON), &parseStruct)
	assert.Error(err)

	okJSON := `{"handle": "blah.com"}`
	err = json.Unmarshal([]byte(okJSON), &parseStruct)
	assert.NoError(err)
}

func TestJSONHandle(t *testing.T) {
	assert := assert.New(t)

	blob := `["atproto.com", "bsky.app"]`
	var handleList []Handle
	if err := json.Unmarshal([]byte(blob), &handleList); err != nil {
		t.Fatal(err)
	}
	assert.Equal(Handle("atproto.com"), handleList[0])
	assert.Equal(Handle("bsky.app"), handleList[1])
}
