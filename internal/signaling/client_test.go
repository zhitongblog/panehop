package signaling

import (
	"context"
	"strings"
	"testing"
)

func TestRedactURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{
			in:   "wss://panehop.doaipm.com/ws?key=ph_fc1e0b5b352942cb3338debf",
			want: "wss://panehop.doaipm.com/ws",
		},
		{
			in:   "wss://panehop.doaipm.com/ws?key=secret&room=123",
			want: "wss://panehop.doaipm.com/ws?room=123",
		},
		{
			in:   "wss://panehop.doaipm.com/ws?Token=abc&API_KEY=xyz",
			want: "wss://panehop.doaipm.com/ws",
		},
		{
			in:   "ws://127.0.0.1:8080/ws",
			want: "ws://127.0.0.1:8080/ws",
		},
	}

	for _, tc := range cases {
		got := RedactURL(tc.in)
		if got != tc.want {
			t.Errorf("RedactURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDialRedactsSecretOnError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Dial(ctx, "wss://panehop.doaipm.com/ws?key=ph_super_secret_123")
	if err == nil {
		t.Fatalf("expected error on canceled context")
	}
	if strings.Contains(err.Error(), "ph_super_secret_123") {
		t.Fatalf("error leaked access key: %v", err)
	}
	if !strings.Contains(err.Error(), "wss://panehop.doaipm.com/ws") {
		t.Fatalf("expected redacted base url in error, got: %v", err)
	}
}
