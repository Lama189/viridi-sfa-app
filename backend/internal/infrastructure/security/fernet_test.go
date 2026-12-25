package security_test

import (
	"testing"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
)

// The key and the token come from the test vectors of the Fernet specification.
func TestDecryptInviteCodeReadsPythonCodes(t *testing.T) {
	const token = "gAAAAAAdwJ6wAAECAwQFBgcICQoLDA0ODy021cpGVWKZ_eEwCGM4BLLF_5CV9dOPmrhuVUPgJobwOz7JcbmrR64jVmpU4IwqDA=="
	u := security.NewUtils(config.AuthConfig{InviteCodeSecretKey: "cw_0x689RpI-jtRR7oE8h_eQsKImvJapLeSbXpwF4e4="})
	if got, err := u.DecryptInviteCode(token); err != nil || got != "hello" {
		t.Fatalf("got %q err=%v", got, err)
	}
	other := security.NewUtils(config.AuthConfig{InviteCodeSecretKey: "other"})
	if _, err := other.DecryptInviteCode(token); err == nil {
		t.Fatal("a wrong key must fail")
	}
}
