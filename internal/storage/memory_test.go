package storage_test

import (
	"fmt"
	"sync"
	"testing"

	"go-url-shortener/internal/storage"
)

func TestMemoryConcurrentAccess(t *testing.T) {
	const workers, writes = 16, 50
	memory := storage.NewMemory()
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			userID := fmt.Sprint(worker % 2)
			for i := 0; i < writes; i++ {
				originalURL := fmt.Sprintf("https://example.com/%s/%d/%d", userID, worker, i)
				id, err := memory.Save(userID, originalURL)
				if err != nil {
					t.Error(err)
					return
				}
				if got, found := memory.Lookup(id); !found || got != originalURL {
					t.Errorf("Lookup(%q) = %q, %t, want %q, true", id, got, found, originalURL)
				}
				if len(memory.UserLinks(userID)) == 0 {
					t.Errorf("no links found for user %q after saving %q", userID, id)
				}
			}
		}(worker)
	}
	wg.Wait()

	ids := make(map[string]bool)
	for _, userID := range []string{"0", "1"} {
		links := memory.UserLinks(userID)
		if want := workers / 2 * writes; len(links) != want {
			t.Errorf("user %q has %d links, want %d", userID, len(links), want)
		}
		for _, link := range links {
			if ids[link.ID] {
				t.Errorf("duplicate short ID %q", link.ID)
			}
			ids[link.ID] = true
			if got, found := memory.Lookup(link.ID); !found || got != link.OriginalURL {
				t.Errorf("link %+v has inconsistent lookup: %q, %t", link, got, found)
			}
		}
	}
}

func TestUserLinksReturnsCopy(t *testing.T) {
	memory := storage.NewMemory()
	const originalURL = "https://example.com"
	id, err := memory.Save("user", originalURL)
	if err != nil {
		t.Fatal(err)
	}

	links := memory.UserLinks("user")
	if len(links) != 1 {
		t.Fatalf("got %d links, want 1", len(links))
	}
	links[0] = storage.Link{}
	got := memory.UserLinks("user")
	if len(got) != 1 || got[0] != (storage.Link{ID: id, OriginalURL: originalURL}) {
		t.Fatalf("stored links changed: %+v", got)
	}
}
