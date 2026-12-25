package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

const (
	fernetVersion    = 0x80
	fernetHeaderSize = 1 + 8 + aes.BlockSize
)

func decryptFernet(key, token string) (string, bool) {
	rawKey, err := base64.URLEncoding.DecodeString(key)
	if err != nil || len(rawKey) != 32 {
		return "", false
	}
	data, err := base64.URLEncoding.DecodeString(token)
	if err != nil || len(data) < fernetHeaderSize+aes.BlockSize+sha256.Size || data[0] != fernetVersion {
		return "", false
	}
	signed, signature := data[:len(data)-sha256.Size], data[len(data)-sha256.Size:]
	mac := hmac.New(sha256.New, rawKey[:16])
	mac.Write(signed)
	if !hmac.Equal(mac.Sum(nil), signature) {
		return "", false
	}

	ciphertext := signed[fernetHeaderSize:]
	if len(ciphertext)%aes.BlockSize != 0 {
		return "", false
	}
	block, err := aes.NewCipher(rawKey[16:])
	if err != nil {
		return "", false
	}
	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, signed[9:fernetHeaderSize]).CryptBlocks(plain, ciphertext)
	padding := int(plain[len(plain)-1])
	if padding == 0 || padding > aes.BlockSize {
		return "", false
	}
	return string(plain[:len(plain)-padding]), true
}
