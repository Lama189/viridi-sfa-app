package security_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
)

func TestPasswordAndJWTAndInviteCode(t *testing.T) {
	u := security.NewUtils(config.AuthConfig{
		SecretKey:           "super-secret-jwt-key",
		InviteCodeSecretKey: "invite-secret",
		AccessTokenTTL:      15 * time.Minute,
		RefreshTokenTTL:     24 * time.Hour,
	})

	hash, err := u.HashPassword("pass123")
	if err != nil {
		t.Fatalf("hash password failed: %v", err)
	}
	if !u.VerifyPassword("pass123", hash) {
		t.Fatal("expected password to verify")
	}
	if u.VerifyPassword("wrong", hash) {
		t.Fatal("expected wrong password to fail")
	}

	access, err := u.GenerateAccessToken("user-1", map[string]any{"role": "admin"})
	if err != nil {
		t.Fatalf("generate access token failed: %v", err)
	}
	claims, err := u.VerifyToken(access, "access")
	if err != nil {
		t.Fatalf("verify access token failed: %v", err)
	}
	if claims["sub"] != "user-1" || claims["role"] != "admin" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if _, err := u.VerifyToken(access, "refresh"); err == nil {
		t.Fatal("expected refresh verification of access token to fail")
	}

	raw, enc, codeHash, err := u.GenerateInviteCode()
	if err != nil {
		t.Fatalf("generate invite code failed: %v", err)
	}
	dec, err := u.DecryptInviteCode(enc)
	if err != nil {
		t.Fatalf("decrypt invite code failed: %v", err)
	}
	if dec != raw || u.HashInviteCode(dec) != codeHash {
		t.Fatalf("invite code mismatch: raw=%s dec=%s", raw, dec)
	}
}

func TestVerifyTelegramInitData(t *testing.T) {
	botToken := "123456:ABC-DEF"
	userJSON := `{"id":42,"first_name":"Ivan"}`
	dataCheck := "auth_date=1700000000\nuser=" + userJSON

	sm := hmac.New(sha256.New, []byte("WebAppData"))
	sm.Write([]byte(botToken))
	secret := sm.Sum(nil)

	cm := hmac.New(sha256.New, secret)
	cm.Write([]byte(dataCheck))
	hashHex := hex.EncodeToString(cm.Sum(nil))

	q := url.Values{}
	q.Set("auth_date", "1700000000")
	q.Set("user", userJSON)
	q.Set("hash", hashHex)

	parsed, err := security.VerifyTelegramInitData(q.Encode(), botToken)
	if err != nil {
		t.Fatalf("verify initData failed: %v", err)
	}
	if parsed.User == nil || parsed.User.ID != 42 {
		t.Fatalf("expected user ID 42, got %+v", parsed.User)
	}
}
