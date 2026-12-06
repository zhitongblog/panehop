package netutil

import (
	"net"
	"testing"
)

func TestIsLocalOrIPHost(t *testing.T) {
	local := []string{"127.0.0.1", "::1", "localhost", "macbook.local", "intranet"}
	for _, h := range local {
		if !IsLocalOrIPHost(h) {
			t.Errorf("IsLocalOrIPHost(%q) = false, want true", h)
		}
	}
	remote := []string{"panehop.doaipm.com", "example.org"}
	for _, h := range remote {
		if IsLocalOrIPHost(h) {
			t.Errorf("IsLocalOrIPHost(%q) = true, want false", h)
		}
	}
}

func TestIsDNSError(t *testing.T) {
	dnsErr := &net.DNSError{Err: "i/o timeout", Name: "panehop.doaipm.com", IsTimeout: true}
	if !IsDNSError(dnsErr) {
		t.Fatalf("expected IsDNSError to recognize *net.DNSError")
	}
	if IsDNSError(nil) {
		t.Fatalf("expected IsDNSError(nil) == false")
	}
}
