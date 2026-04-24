package events

import "testing"

func TestResolveUpstreamWSURL_AppendsMessagePathAndToken(t *testing.T) {
	t.Parallel()

	got, err := resolveUpstreamWSURL("ws://freqtrade:8080", "ftbot-ws-token")
	if err != nil {
		t.Fatalf("resolveUpstreamWSURL() error = %v", err)
	}

	want := "ws://freqtrade:8080/api/v1/message/ws?token=ftbot-ws-token"
	if got != want {
		t.Fatalf("resolveUpstreamWSURL() = %q, want %q", got, want)
	}
}

func TestResolveUpstreamWSURL_ReplacesExistingTokenOnMessageEndpoint(t *testing.T) {
	t.Parallel()

	got, err := resolveUpstreamWSURL("ws://freqtrade:8080/api/v1/message/ws?token=old-token", "new-token")
	if err != nil {
		t.Fatalf("resolveUpstreamWSURL() error = %v", err)
	}

	want := "ws://freqtrade:8080/api/v1/message/ws?token=new-token"
	if got != want {
		t.Fatalf("resolveUpstreamWSURL() = %q, want %q", got, want)
	}
}
