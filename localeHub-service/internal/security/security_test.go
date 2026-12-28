package security

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("StrongPass123!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("expected argon2id PHC format, got %s", hash)
	}
	ok, err := VerifyPassword("StrongPass123!", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid password to verify, ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("WrongPass123!", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong password to fail, ok=%v err=%v", ok, err)
	}
}

func TestJWTSignAndVerify(t *testing.T) {
	mgr := NewJWTManager("super-secret-key-at-least-32-characters-long", 15*time.Minute)
	uid := uuid.New()
	tok, _, err := mgr.Sign(uid, "admin@example.com", "Admin", "super_admin")
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}
	claims, err := mgr.Verify(tok)
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if claims.UserID != uid || claims.Email != "admin@example.com" || claims.GlobalRole != "super_admin" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestGenerateDeliveryAPIKey(t *testing.T) {
	full, prefix, hash, err := GenerateDeliveryAPIKey()
	if err != nil {
		t.Fatalf("GenerateDeliveryAPIKey failed: %v", err)
	}
	if !strings.HasPrefix(full, prefix+"_") || !strings.HasPrefix(prefix, "lh_live_") {
		t.Fatalf("unexpected key format: prefix=%s full=%s", prefix, full)
	}
	if SHA256Hex(full) != hash || len(hash) != 64 {
		t.Fatalf("hash mismatch")
	}
}
