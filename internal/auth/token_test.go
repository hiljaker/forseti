package auth

import (
	"strings"
	"testing"
)

func TestToken(t *testing.T) {
	first, err := newToken()
	if err != nil {
		t.Fatalf("newToken() error = %v", err)
	}
	second, err := newToken()
	if err != nil {
		t.Fatalf("newToken() second error = %v", err)
	}

	if first == "" || second == "" {
		t.Fatal("newToken() returned empty token")
	}
	if first == second {
		t.Error("newToken() returned duplicate token")
	}
	if got := hashToken(first); len(got) != 64 {
		t.Errorf("hashToken() length = %d, want 64", len(got))
	}
	if got := hashToken(first); got != hashToken(first) {
		t.Error("hashToken() is not deterministic")
	}
	if strings.Contains(hashToken(first), first) {
		t.Error("hashToken() returned the token")
	}
}
