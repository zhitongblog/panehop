package agent

import (
	"net"
	"testing"
)

func TestShouldUseICEIP(t *testing.T) {
	blocked := []string{"198.18.0.1", "198.19.255.254", "169.254.1.2", "fe80::1"}
	for _, s := range blocked {
		if shouldUseICEIP(net.ParseIP(s)) {
			t.Errorf("shouldUseICEIP(%s) = true, want false", s)
		}
	}
	allowed := []string{"192.168.5.103", "10.0.0.5", "100.64.0.12", "1.1.1.1", "2409:8a00::1"}
	for _, s := range allowed {
		if !shouldUseICEIP(net.ParseIP(s)) {
			t.Errorf("shouldUseICEIP(%s) = false, want true", s)
		}
	}
}
