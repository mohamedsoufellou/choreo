package networklog_test

import (
	"testing"

	"github.com/go-rod/rod/lib/proto"
	"github.com/mohamedsoufellou/choreo/internal/networklog"
)

func TestBufferSnapshotAndClear(t *testing.T) {
	buf := networklog.NewBuffer()
	buf.Append(networklog.Entry{ID: "1", Method: "GET", URL: "https://example.com"})

	snap := buf.Snapshot()
	if len(snap) != 1 || snap[0].URL != "https://example.com" {
		t.Fatalf("snapshot = %+v", snap)
	}

	buf.Clear()
	if len(buf.Snapshot()) != 0 {
		t.Fatal("expected empty buffer after clear")
	}
}

func TestDecodeBodyBase64(t *testing.T) {
	got := networklog.DecodeBody("aGVsbG8=", true)
	if got != "hello" {
		t.Fatalf("DecodeBody = %q, want hello", got)
	}
}

func TestOnRequestSkipsWebSocket(t *testing.T) {
	buf := networklog.NewBuffer()
	buf.OnRequest("ws-1", &proto.NetworkRequest{URL: "wss://example.com"}, proto.NetworkResourceTypeWebSocket, 0)
	if len(buf.Snapshot()) != 0 {
		t.Fatal("websocket request should be skipped")
	}
}
