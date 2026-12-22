package auth_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-url-shortener/internal/auth"
)

func TestCookieSignature(t *testing.T) {
	const key = "test-cookie-key"
	cookies := auth.New(key)
	userID, cookie, err := cookies.NewCookie()
	if err != nil {
		t.Fatal(err)
	}

	id, signature, found := strings.Cut(cookie.Value, ":")
	decodedID, err := hex.DecodeString(id)
	if !found || id != userID || err != nil || len(decodedID) != 16 {
		t.Fatalf("invalid user ID in cookie: %q, err = %v", id, err)
	}
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(id))
	if want := hex.EncodeToString(mac.Sum(nil)); signature != want {
		t.Fatalf("signature = %q, want %q", signature, want)
	}

	changed, err := hex.DecodeString(signature)
	if err != nil {
		t.Fatal(err)
	}
	changed[0] ^= 1

	tests := []struct {
		name  string
		value string
		err   error
	}{
		{name: "valid", value: cookie.Value},
		{name: "changed signature", value: id + ":" + hex.EncodeToString(changed), err: auth.ErrInvalidSignature},
		{name: "changed user ID", value: id + "a:" + signature, err: auth.ErrInvalidSignature},
		{name: "non-hex signature", value: id + ":invalid", err: auth.ErrInvalidSignature},
		{name: "empty signature", value: id + ":", err: auth.ErrInvalidSignature},
		{name: "empty cookie", err: auth.ErrMalformedCookie},
		{name: "missing ID", value: ":" + signature, err: auth.ErrMalformedCookie},
		{name: "missing separator", value: id, err: auth.ErrMalformedCookie},
		{name: "extra separator", value: id + "::" + signature, err: auth.ErrMalformedCookie},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/api/user/urls", nil)
			r.AddCookie(&http.Cookie{Name: "user_id", Value: tt.value})
			got, err := cookies.UserID(r)
			if !errors.Is(err, tt.err) {
				t.Fatalf("UserID error = %v, want %v", err, tt.err)
			}
			if tt.err == nil && got != userID {
				t.Fatalf("UserID = %q, want %q", got, userID)
			}
		})
	}
}
