package events

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	comatproto "github.com/bluesky-social/indigo/api/atproto"
	lexutil "github.com/bluesky-social/indigo/lex/util"
	"github.com/gorilla/websocket"
	cid "github.com/ipfs/go-cid"
	"github.com/stretchr/testify/require"
	cbg "github.com/whyrusleeping/cbor-gen"
)

type consumerRecordingScheduler struct {
	events []*XRPCStreamEvent
}

func (s *consumerRecordingScheduler) AddWork(_ context.Context, _ string, evt *XRPCStreamEvent) error {
	s.events = append(s.events, evt)
	return nil
}

func (s *consumerRecordingScheduler) Shutdown() {}

func consumerCommitFrame(t *testing.T, seq int64) []byte {
	t.Helper()
	commitCID, err := cid.Decode("bafyreidfayvfuwqa7qlnopdjiqrxzs6blmoeu4rujcjtnci5beludirz2a")
	require.NoError(t, err)
	evt := &XRPCStreamEvent{RepoCommit: &comatproto.SyncSubscribeRepos_Commit{
		Repo:   "did:example:123",
		Rev:    "3jzfcijpj2z2a",
		Seq:    seq,
		Time:   "2024-10-23T17:51:19.128Z",
		Commit: lexutil.LexLink(commitCID),
	}}
	var buf bytes.Buffer
	require.NoError(t, evt.Serialize(&buf))
	return buf.Bytes()
}

func consumerMalformedCommitFrame(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	header := EventHeader{Op: EvtKindMessage, MsgType: "#commit"}
	require.NoError(t, header.MarshalCBOR(&buf))
	cw := cbg.NewCborWriter(&buf)
	require.NoError(t, cw.WriteMajorTypeHeader(cbg.MajMap, 1))
	require.NoError(t, cw.WriteMajorTypeHeader(cbg.MajTextString, 3))
	_, err := cw.WriteString("seq")
	require.NoError(t, err)
	require.NoError(t, cw.WriteMajorTypeHeader(cbg.MajTextString, 3))
	_, err = cw.WriteString("two")
	require.NoError(t, err)
	return buf.Bytes()
}

func TestHandleRepoStreamSkipsMalformedFrames(t *testing.T) {
	tests := []struct {
		name        string
		frame       []byte
		messageType int
	}{
		{name: "header", frame: []byte{0x01}, messageType: websocket.BinaryMessage},
		{name: "commit payload", frame: consumerMalformedCommitFrame(t), messageType: websocket.BinaryMessage},
		{name: "message type", frame: consumerCommitFrame(t, 2), messageType: websocket.TextMessage},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			frames := []struct {
				payload     []byte
				messageType int
			}{
				{payload: consumerCommitFrame(t, 1), messageType: websocket.BinaryMessage},
				{payload: test.frame, messageType: test.messageType},
				{payload: consumerCommitFrame(t, 3), messageType: websocket.BinaryMessage},
			}
			serverErr := make(chan error, 1)
			upgrader := websocket.Upgrader{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				con, err := upgrader.Upgrade(w, r, nil)
				if err != nil {
					serverErr <- err
					return
				}
				defer con.Close()
				for _, frame := range frames {
					if err := con.WriteMessage(frame.messageType, frame.payload); err != nil {
						serverErr <- err
						return
					}
				}
				serverErr <- con.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
			}))
			defer srv.Close()

			url := "ws" + strings.TrimPrefix(srv.URL, "http")
			con, _, err := websocket.DefaultDialer.Dial(url, nil)
			require.NoError(t, err)
			defer con.Close()
			sched := &consumerRecordingScheduler{}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			err = HandleRepoStream(ctx, con, sched, nil)
			require.ErrorContains(t, err, "con err at read")
			select {
			case err := <-serverErr:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for the WebSocket server")
			}
			require.Len(t, sched.events, 2)
			require.Equal(t, int64(1), sched.events[0].RepoCommit.Seq)
			require.Equal(t, int64(3), sched.events[1].RepoCommit.Seq)
		})
	}
}
