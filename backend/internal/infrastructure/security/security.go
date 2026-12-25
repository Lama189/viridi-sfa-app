package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidToken     = errors.New("invalid or expired token")
	ErrInvalidInitData  = errors.New("invalid telegram initData")
	ErrMissingBotToken  = errors.New("telegram bot token is not configured")
	ErrInvalidInviteKey = errors.New("invalid invite code secret key")
)

type Utils struct {
	secretKey       []byte
	inviteKey       [32]byte
	legacyInviteKey string
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
}

func NewUtils(cfg config.AuthConfig) *Utils {
	accessTTL := cfg.AccessTokenTTL
	if accessTTL <= 0 {
		accessTTL = 15 * time.Minute
	}
	refreshTTL := cfg.RefreshTokenTTL
	if refreshTTL <= 0 {
		refreshTTL = 30 * 24 * time.Hour
	}
	return &Utils{
		secretKey:       []byte(cfg.SecretKey),
		inviteKey:       sha256.Sum256([]byte(cfg.InviteCodeSecretKey)),
		legacyInviteKey: cfg.InviteCodeSecretKey,
		accessTokenTTL:  accessTTL,
		refreshTokenTTL: refreshTTL,
	}
}

func (u *Utils) HashPassword(password string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hashed), nil
}

func (u *Utils) VerifyPassword(plainPassword, hashedPassword string) bool {
	if hashedPassword == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(plainPassword)) == nil
}

func (u *Utils) GenerateAccessToken(sub string, extra map[string]any) (string, error) {
	return u.generateToken(sub, "access", u.accessTokenTTL, extra)
}

func (u *Utils) GenerateRefreshToken(sub string, extra map[string]any) (string, error) {
	return u.generateToken(sub, "refresh", u.refreshTokenTTL, extra)
}

func (u *Utils) generateToken(sub, tokenType string, ttl time.Duration, extra map[string]any) (string, error) {
	claims := jwt.MapClaims{
		"sub":  sub,
		"type": tokenType,
		"exp":  time.Now().UTC().Add(ttl).Unix(),
	}
	for k, v := range extra {
		claims[k] = v
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(u.secretKey)
	if err != nil {
		return "", fmt.Errorf("sign token: %w", err)
	}
	return signed, nil
}

func (u *Utils) VerifyToken(tokenStr, expectedType string) (jwt.MapClaims, error) {
	tok, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrInvalidToken
		}
		return u.secretKey, nil
	})
	if err != nil || !tok.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return nil, ErrInvalidToken
	}

	sub, ok := claims["sub"].(string)
	if !ok || sub == "" {
		return nil, ErrInvalidToken
	}

	tokType, _ := claims["type"].(string)
	if expectedType != "" && tokType != expectedType {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

func (u *Utils) GenerateInviteCode() (rawCode, encryptedCode, codeHash string, err error) {
	buf := make([]byte, 12)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("generate random invite code: %w", err)
	}
	rawCode = base64.RawURLEncoding.EncodeToString(buf)
	encryptedCode, err = u.EncryptInviteCode(rawCode)
	if err != nil {
		return "", "", "", err
	}
	codeHash = u.HashInviteCode(rawCode)
	return rawCode, encryptedCode, codeHash, nil
}

func (u *Utils) EncryptInviteCode(code string) (string, error) {
	block, err := aes.NewCipher(u.inviteKey[:])
	if err != nil {
		return "", fmt.Errorf("aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("nonce: %w", err)
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(code), nil)
	return base64.URLEncoding.EncodeToString(ciphertext), nil
}

func (u *Utils) DecryptInviteCode(encryptedCode string) (string, error) {
	if code, ok := decryptFernet(u.legacyInviteKey, encryptedCode); ok {
		return code, nil
	}
	data, err := base64.URLEncoding.DecodeString(encryptedCode)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidInviteKey, err)
	}
	block, err := aes.NewCipher(u.inviteKey[:])
	if err != nil {
		return "", fmt.Errorf("aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("gcm: %w", err)
	}
	if len(data) < gcm.NonceSize() {
		return "", ErrInvalidInviteKey
	}
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidInviteKey, err)
	}
	return string(plain), nil
}

func (u *Utils) HashInviteCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

type TelegramUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type TelegramInitData struct {
	Raw  map[string]string
	User *TelegramUser
}

func VerifyTelegramInitData(initData, botToken string) (*TelegramInitData, error) {
	if botToken == "" {
		return nil, ErrMissingBotToken
	}

	values, err := url.ParseQuery(initData)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidInitData, err)
	}

	receivedHash := values.Get("hash")
	if receivedHash == "" {
		return nil, fmt.Errorf("%w: missing hash", ErrInvalidInitData)
	}

	raw := make(map[string]string, len(values))
	keys := make([]string, 0, len(values))
	for k, v := range values {
		if k == "hash" {
			continue
		}
		if len(v) > 0 {
			raw[k] = v[0]
		} else {
			raw[k] = ""
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, raw[k]))
	}
	dataCheckString := strings.Join(parts, "\n")

	secretMAC := hmac.New(sha256.New, []byte("WebAppData"))
	secretMAC.Write([]byte(botToken))
	secretKey := secretMAC.Sum(nil)

	calcMAC := hmac.New(sha256.New, secretKey)
	calcMAC.Write([]byte(dataCheckString))
	calculatedHash := hex.EncodeToString(calcMAC.Sum(nil))

	if !hmac.Equal([]byte(strings.ToLower(calculatedHash)), []byte(strings.ToLower(receivedHash))) {
		return nil, fmt.Errorf("%w: signature mismatch", ErrInvalidInitData)
	}

	res := &TelegramInitData{Raw: raw}
	if userStr, ok := raw["user"]; ok && userStr != "" {
		var u TelegramUser
		if err := json.Unmarshal([]byte(userStr), &u); err == nil {
			res.User = &u
		}
	}
	return res, nil
}
