package auth

import (
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	h, err := HashPassword("s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "s3cret") || CheckPassword(h, "wrong") {
		t.Error("bcrypt round-trip failed")
	}
	if CheckPasswordTimingSafe("", false, "s3cret") {
		t.Error("missing user must never authenticate")
	}
}

func TestTokenHashing(t *testing.T) {
	tok, hash := NewToken()
	if tok == hash || HashToken(tok) != hash || len(tok) < 40 {
		t.Errorf("token=%q hash=%q", tok, hash)
	}
}

func TestLimiterLocksAndRecovers(t *testing.T) {
	now := time.Unix(0, 0)
	l := NewLimiter(5, 30*time.Second)
	l.now = func() time.Time { return now }

	for i := 4; i >= 1; i-- {
		if left := l.Fail("ip|admin"); left != i {
			t.Fatalf("left = %d, want %d", left, i)
		}
	}
	if left := l.Fail("ip|admin"); left != 0 {
		t.Fatalf("5th failure should lock, left = %d", left)
	}
	if ok, wait := l.Check("ip|admin"); ok || wait != 30*time.Second {
		t.Fatalf("Check after lock = %v, %v", ok, wait)
	}
	if ok, _ := l.Check("other-ip|admin"); !ok {
		t.Error("lock must be scoped to its key")
	}
	now = now.Add(31 * time.Second)
	if ok, _ := l.Check("ip|admin"); !ok {
		t.Error("lock should expire")
	}
	l.Fail("ip|admin")
	l.Success("ip|admin")
	if left := l.Fail("ip|admin"); left != 4 {
		t.Errorf("success should reset the counter, left = %d", left)
	}
}
