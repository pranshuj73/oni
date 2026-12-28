//go:build live

// Live health check for the AniList GraphQL API. Run with:
//
//	go test -tags live -v -run Live ./...
package anilist

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// TestLiveAniListSearch uses the public (unauthenticated) search query to
// confirm the API is reachable and the response shape still matches our types.
func TestLiveAniListSearch(t *testing.T) {
	c := &Client{httpClient: &http.Client{Timeout: 30 * time.Second}}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	results, err := c.SearchAnime(ctx, "One Piece", false)
	if err != nil {
		t.Fatalf("AniList search failed: %v", err)
	}
	if len(results) == 0 {
		t.Fatalf("AniList search returned no results; schema may have changed")
	}
	if results[0].ID == 0 {
		t.Fatalf("first result has no ID; response decoding likely broken: %+v", results[0])
	}
	t.Logf("first result: id=%d", results[0].ID)
}
