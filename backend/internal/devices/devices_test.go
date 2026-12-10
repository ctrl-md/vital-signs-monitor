package devices

import (
	"strings"
	"testing"
)

func TestNewTokenIsRandomAndPrefixed(t *testing.T) {
	a, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewToken()
	if a == b {
		t.Fatal("two tokens must differ")
	}
	if !strings.HasPrefix(a, "vw_") || len(a) != 3+64 {
		t.Fatalf("bad token shape: %q", a)
	}
}

func TestHashTokenIsStableAndNotTheToken(t *testing.T) {
	h1, h2 := HashToken("vw_abc"), HashToken("vw_abc")
	if h1 != h2 || len(h1) != 64 || strings.Contains(h1, "abc") {
		t.Fatalf("bad hash %q", h1)
	}
	if HashToken("vw_abd") == h1 {
		t.Fatal("different tokens must hash differently")
	}
}
