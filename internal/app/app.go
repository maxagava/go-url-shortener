package app

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"go-url-shortener/internal/auth"
	"go-url-shortener/internal/storage"
)

const maxRequestBody = 64 << 10

type application struct {
	baseURL string
	cookies auth.Cookies
	store   *storage.Memory
}

type userLink struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func New(baseURL, cookieKey string) http.Handler {
	app := &application{
		baseURL: strings.TrimRight(baseURL, "/"),
		cookies: auth.New(cookieKey),
		store:   storage.NewMemory(),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/shorten", app.shorten)
	mux.HandleFunc("GET /api/user/urls", app.userURLs)
	mux.HandleFunc("GET /{id}", app.redirect)
	return mux
}

func (a *application) shorten(w http.ResponseWriter, r *http.Request) {
	var request struct {
		URL string `json:"url"`
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&request)
	if err == nil {
		err = decoder.Decode(new(json.RawMessage))
		if err == nil {
			err = errors.New("unexpected second JSON value")
		} else if err == io.EOF {
			err = nil
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "invalid JSON body", http.StatusBadRequest)
		}
		return
	}
	if !validURL(request.URL) {
		http.Error(w, "expected an absolute HTTP or HTTPS URL", http.StatusBadRequest)
		return
	}

	var cookie *http.Cookie
	userID, err := a.cookies.UserID(r)
	if err != nil {
		userID, cookie, err = a.cookies.NewCookie()
		if err != nil {
			internalError(w, err)
			return
		}
	}

	id, err := a.store.Save(userID, request.URL)
	if err != nil {
		internalError(w, err)
		return
	}
	if cookie != nil {
		http.SetCookie(w, cookie)
	}
	writeJSON(w, struct {
		Result string `json:"result"`
	}{Result: a.shortURL(id)})
}

func (a *application) redirect(w http.ResponseWriter, r *http.Request) {
	originalURL, found := a.store.Lookup(r.PathValue("id"))
	if !found {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, originalURL, http.StatusTemporaryRedirect)
}

func (a *application) userURLs(w http.ResponseWriter, r *http.Request) {
	userID, err := a.cookies.UserID(r)
	if errors.Is(err, auth.ErrMalformedCookie) {
		http.Error(w, "malformed user cookie", http.StatusUnauthorized)
		return
	}
	if err != nil {
		_, cookie, err := a.cookies.NewCookie()
		if err != nil {
			internalError(w, err)
			return
		}
		http.SetCookie(w, cookie)
		w.WriteHeader(http.StatusNoContent)
		return
	}

	links := a.store.UserLinks(userID)
	if len(links) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	response := make([]userLink, 0, len(links))
	for _, link := range links {
		response = append(response, userLink{
			ShortURL:    a.shortURL(link.ID),
			OriginalURL: link.OriginalURL,
		})
	}
	writeJSON(w, response)
}

func (a *application) shortURL(id string) string {
	return a.baseURL + "/" + id
}

func validURL(raw string) bool {
	if strings.ContainsFunc(raw, unicode.IsSpace) {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return false
	}
	_, err = url.QueryUnescape(parsed.RawQuery)
	return err == nil
}

func writeJSON(w http.ResponseWriter, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if _, err := w.Write(body); err != nil {
		log.Printf("write HTTP response: %v", err)
	}
}

func internalError(w http.ResponseWriter, err error) {
	log.Print(err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}
