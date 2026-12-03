package ice

import "testing"

func TestWebSocketToHTTP(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"wss://panehop.doaipm.com/ws", "https://panehop.doaipm.com"},
		{"wss://panehop.doaipm.com/ws?key=secret123", "https://panehop.doaipm.com"},
		{"ws://127.0.0.1:8080/ws?key=abc", "http://127.0.0.1:8080"},
		{"ws://192.168.5.103:8080/ws", "http://192.168.5.103:8080"},
		{" https://panehop.doaipm.com/ ", "https://panehop.doaipm.com"},
	}
	for _, tc := range cases {
		if got := WebSocketToHTTP(tc.in); got != tc.want {
			t.Errorf("WebSocketToHTTP(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
