package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const cookieName = "user_id"

var (
	ErrMalformedCookie  = errors.New("malformed user cookie")
	ErrInvalidSignature = errors.New("invalid cookie signature")
)

type Cookies struct {
	key []byte
}

func New(key string) Cookies {
	return Cookies{key: []byte(key)}
}

func (c Cookies) NewCookie() (string, *http.Cookie, error) {
	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return "", nil, fmt.Errorf("generate user ID: %w", err)
	}

	userID := hex.EncodeToString(randomID[:])
	return userID, &http.Cookie{
		Name:     cookieName,
		Value:    userID + ":" + hex.EncodeToString(c.sign(userID)),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}, nil
}

func (c Cookies) UserID(r *http.Request) (string, error) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		// net/http пропускает поля с недопустимыми символами в значениях.
		for _, line := range r.Header.Values("Cookie") {
			for _, field := range strings.Split(line, ";") {
				name, _, _ := strings.Cut(field, "=")
				if strings.TrimSpace(name) == cookieName {
					return "", ErrMalformedCookie
				}
			}
		}
		return "", err
	}

	userID, signature, found := strings.Cut(cookie.Value, ":")
	if !found || strings.TrimSpace(userID) == "" || strings.Contains(signature, ":") {
		return "", ErrMalformedCookie
	}

	decoded, err := hex.DecodeString(signature)
	if err != nil || !hmac.Equal(decoded, c.sign(userID)) {
		return "", ErrInvalidSignature
	}

	return userID, nil
}

func (c Cookies) sign(userID string) []byte {
	mac := hmac.New(sha256.New, c.key)
	mac.Write([]byte(userID)) // hash.Hash.Write всегда возвращает nil.
	return mac.Sum(nil)
}
