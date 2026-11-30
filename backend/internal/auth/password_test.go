package auth

import "testing"

func TestHashPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("senha-muito-segura")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	ok, err := VerifyPassword(hash, "senha-muito-segura")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !ok {
		t.Fatal("correct password was rejected")
	}
}

func TestHashPasswordIsSalted(t *testing.T) {
	a, err := HashPassword("mesma-senha")
	if err != nil {
		t.Fatalf("hash a: %v", err)
	}
	b, err := HashPassword("mesma-senha")
	if err != nil {
		t.Fatalf("hash b: %v", err)
	}
	if a == b {
		t.Fatal("two hashes of the same password must differ (salt is missing)")
	}
}

func TestVerifyPasswordRejects(t *testing.T) {
	hash, err := HashPassword("senha-certa")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	cases := []struct {
		name string
		in   string
	}{
		{"wrong password", "senha-errada"},
		{"empty", ""},
		{"prefix", "senha"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, err := VerifyPassword(hash, tc.in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ok {
				t.Fatal("wrong password accepted")
			}
		})
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	bad := []string{
		"",
		"plaintext",
		"argon2id$v=19$m=65536,t=3,p=2$onlythree",
		"bcrypt$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"argon2id$v=99$m=65536,t=3,p=2$c2FsdA$aGFzaA",
	}

	for _, hash := range bad {
		if _, err := VerifyPassword(hash, "x"); err == nil {
			t.Fatalf("expected error for malformed hash %q", hash)
		}
	}
}
