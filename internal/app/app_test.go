package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-url-shortener/internal/app"
)

const (
	baseURL   = "http://localhost:8080"
	cookieKey = "test-cookie-key"
)

func TestShortenAndRedirect(t *testing.T) {
	handler := app.New(baseURL, cookieKey)
	const originalURL = "https://example.com/a%20b?a=1&b=2#part"
	shortURL, _ := shorten(t, handler, originalURL, nil)

	response := request(handler, http.MethodGet, shortURL, "", nil)
	requireStatus(t, response, http.StatusTemporaryRedirect)
	if location := response.Header().Get("Location"); location != originalURL {
		t.Fatalf("Location = %q, want %q", location, originalURL)
	}

	response = request(handler, http.MethodGet, "/unknown", "", nil)
	requireStatus(t, response, http.StatusNotFound)
}

func TestUserURLsAreIsolated(t *testing.T) {
	handler := app.New(baseURL, cookieKey)
	const firstURL = "https://example.com/first"
	const secondURL = "http://example.org/second"
	firstShort, firstCookie := shorten(t, handler, firstURL, nil)
	secondShort, replacement := shorten(t, handler, secondURL, firstCookie)
	if replacement != nil {
		t.Fatal("valid user cookie was replaced")
	}
	thirdShort, secondCookie := shorten(t, handler, firstURL, nil)
	if thirdShort == firstShort || thirdShort == secondShort || firstShort == secondShort {
		t.Fatal("expected a distinct short URL for each request")
	}
	if firstCookie.Value == secondCookie.Value {
		t.Fatal("expected distinct user cookies")
	}

	type link struct {
		ShortURL    string `json:"short_url"`
		OriginalURL string `json:"original_url"`
	}
	tests := []struct {
		name   string
		cookie *http.Cookie
		want   []link
	}{
		{"first user", firstCookie, []link{{firstShort, firstURL}, {secondShort, secondURL}}},
		{"second user", secondCookie, []link{{thirdShort, firstURL}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := request(handler, http.MethodGet, "/api/user/urls", "", tt.cookie)
			var got []link
			requireJSON(t, response, &got)
			if len(got) != len(tt.want) {
				t.Fatalf("links = %+v, want %+v", got, tt.want)
			}
			for i, want := range tt.want {
				if got[i] != want {
					t.Errorf("link %d = %+v, want %+v", i, got[i], want)
				}
			}
		})
	}
}

func TestUserURLsWithoutUsableCookie(t *testing.T) {
	handler := app.New(baseURL, cookieKey)
	_, owner := shorten(t, handler, "https://example.com/owner", nil)
	tampered := *owner
	last := len(tampered.Value) - 1
	replacement := "0"
	if tampered.Value[last] == '0' {
		replacement = "1"
	}
	tampered.Value = tampered.Value[:last] + replacement

	tests := []struct {
		name       string
		cookie     *http.Cookie
		status     int
		wantCookie bool
	}{
		{"missing cookie", nil, http.StatusNoContent, true},
		{"empty cookie", &http.Cookie{Name: "user_id"}, http.StatusUnauthorized, false},
		{"missing ID", &http.Cookie{Name: "user_id", Value: ":abcd"}, http.StatusUnauthorized, false},
		{"missing separator", &http.Cookie{Name: "user_id", Value: "malformed"}, http.StatusUnauthorized, false},
		{"invalid signature", &tampered, http.StatusNoContent, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := request(handler, http.MethodGet, "/api/user/urls", "", tt.cookie)
			requireStatus(t, response, tt.status)
			if !tt.wantCookie {
				if got := response.Header().Get("Set-Cookie"); got != "" {
					t.Fatalf("unexpected Set-Cookie = %q", got)
				}
				return
			}

			requireEmpty(t, response)
			cookie := requireCookie(t, response)
			if strings.SplitN(cookie.Value, ":", 2)[0] == strings.SplitN(owner.Value, ":", 2)[0] {
				t.Fatal("expected a new user ID")
			}
			response = request(handler, http.MethodGet, "/api/user/urls", "", cookie)
			requireStatus(t, response, http.StatusNoContent)
			requireEmpty(t, response)
			if got := response.Header().Get("Set-Cookie"); got != "" {
				t.Fatalf("valid cookie was replaced: %q", got)
			}
		})
	}
}

func TestShortenReplacesInvalidCookie(t *testing.T) {
	handler := app.New(baseURL, cookieKey)
	for _, value := range []string{"", ":abcd", "user:abcd"} {
		_, cookie := shorten(t, handler, "https://example.com/path", &http.Cookie{Name: "user_id", Value: value})
		if cookie == nil || cookie.Value == value {
			t.Errorf("expected a replacement for cookie %q", value)
		}
	}
}

func TestUserURLsRejectsInvalidCookieHeader(t *testing.T) {
	handler := app.New(baseURL, cookieKey)
	r := httptest.NewRequest(http.MethodGet, "/api/user/urls", nil)
	r.Header.Set("Cookie", `other=value; user_id=bad"value`)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, r)
	requireStatus(t, response, http.StatusUnauthorized)
}

func TestShortenRejectsInvalidInput(t *testing.T) {
	handler := app.New(baseURL, cookieKey)
	tests := []struct {
		name string
		body string
	}{
		{"empty body", ""},
		{"malformed JSON", `{"url":`},
		{"trailing data", `{"url":"https://example.com"} {}`},
		{"unknown field", `{"url":"https://example.com","other":true}`},
		{"wrong type", `{"url":1}`},
		{"missing URL", `{}`},
		{"empty URL", `{"url":""}`},
		{"relative URL", `{"url":"/path"}`},
		{"missing scheme", `{"url":"//example.com/path"}`},
		{"invalid scheme", `{"url":"ftp://example.com/path"}`},
		{"missing host", `{"url":"https:///path"}`},
		{"port without host", `{"url":"https://:8080/path"}`},
		{"URL with a space", `{"url":"https://example.com/a b"}`},
		{"invalid escape", `{"url":"https://example.com/?q=%ZZ"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := request(handler, http.MethodPost, "/api/shorten", tt.body, nil)
			requireStatus(t, response, http.StatusBadRequest)
			if got := response.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
				t.Errorf("Content-Type = %q, want text/plain; charset=utf-8", got)
			}
			if got := response.Header().Get("Set-Cookie"); got != "" {
				t.Errorf("unexpected Set-Cookie = %q", got)
			}
		})
	}

	body := `{"url":"https://example.com/` + strings.Repeat("a", 64<<10) + `"}`
	response := request(handler, http.MethodPost, "/api/shorten", body, nil)
	requireStatus(t, response, http.StatusRequestEntityTooLarge)
}

func shorten(t *testing.T, handler http.Handler, originalURL string, cookie *http.Cookie) (string, *http.Cookie) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"url": originalURL})
	if err != nil {
		t.Fatal(err)
	}
	response := request(handler, http.MethodPost, "/api/shorten", string(body), cookie)
	var result struct {
		Result string `json:"result"`
	}
	requireJSON(t, response, &result)
	if id, ok := strings.CutPrefix(result.Result, baseURL+"/"); !ok || id == "" || strings.Contains(id, "/") {
		t.Fatalf("invalid short URL = %q", result.Result)
	}
	if cookie != nil && response.Header().Get("Set-Cookie") == "" {
		return result.Result, nil
	}
	return result.Result, requireCookie(t, response)
}

func request(handler http.Handler, method, target, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, r)
	return response
}

func requireStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("status = %d, want %d, body = %q", response.Code, want, response.Body)
	}
}

func requireJSON(t *testing.T, response *httptest.ResponseRecorder, target any) {
	t.Helper()
	requireStatus(t, response, http.StatusOK)
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
		t.Fatal(err)
	}
}

func requireEmpty(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	if response.Body.Len() != 0 || response.Header().Get("Content-Type") != "" {
		t.Fatalf("expected no content, got body %q and headers %v", response.Body, response.Header())
	}
}

func requireCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	result := response.Result()
	defer result.Body.Close()
	cookies := result.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected one cookie, got %v", cookies)
	}
	cookie := cookies[0]
	if cookie.Name != "user_id" || cookie.Value == "" || cookie.Path != "/" ||
		!cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %v", cookie)
	}
	return cookie
}
