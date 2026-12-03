package security

import "testing"

func TestArgon2idPasswordHashAndVerify(t *testing.T) {
	h1, err := HashPassword("rahasia-warkop-123")
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	h2, err := HashPassword("rahasia-warkop-123")
	if err != nil {
		t.Fatalf("second hash failed: %v", err)
	}
	if h1 == h2 {
		t.Fatal("expected unique random salt per password hash")
	}

	ok, err := VerifyPassword("rahasia-warkop-123", h1)
	if err != nil || !ok {
		t.Fatalf("expected password verification to succeed, err=%v", err)
	}

	ok, err = VerifyPassword("salah-password", h1)
	if err != nil {
		t.Fatalf("unexpected error on wrong password: %v", err)
	}
	if ok {
		t.Fatal("expected wrong password to fail verification")
	}
}

func TestRandomTokenAndHash(t *testing.T) {
	t1, err := GenerateRandomToken(24)
	if err != nil || len(t1) < 20 {
		t.Fatalf("unexpected token: %q, err=%v", t1, err)
	}
	t2, _ := GenerateRandomToken(24)
	if t1 == t2 {
		t.Fatal("expected distinct cryptographic tokens")
	}
	if HashToken(t1) != HashToken(t1) {
		t.Fatal("expected deterministic SHA-256 token hash")
	}
}
