//go:build live

// Live health checks for every streaming provider and the upstream services
// they depend on. These hit the real internet, so they are excluded from the
// default `go test ./...` run.
//
// Run them with:
//
//	go test -tags live -v -run Live ./...
//
// A failing subtest means that service is down or has changed its
// API/HTML and the corresponding provider likely needs an update.
package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A popular show that every provider should carry.
// AniList ID 154587 = Frieren: Beyond Journey's End.
const (
	liveMediaID    = 154587
	liveEpisode    = 1
	liveTitle      = "Frieren"
	liveQuality    = "best"
	liveSubOrDub   = "sub"
	perStepTimeout = 45 * time.Second
)

// TestLiveUpstreams checks the non-provider services the providers rely on.
func TestLiveUpstreams(t *testing.T) {
	t.Run("mal-backup mapping", func(t *testing.T) {
		url := fmt.Sprintf("https://raw.githubusercontent.com/bal-mackup/mal-backup/master/anilist/anime/%d.json", liveMediaID)
		body := liveGet(t, url)
		var m struct {
			Sites map[string]json.RawMessage `json:"Sites"`
		}
		if err := json.Unmarshal(body, &m); err != nil {
			t.Fatalf("mapping JSON no longer parses: %v", err)
		}
		if len(m.Sites) == 0 {
			t.Fatalf("mapping has no Sites entries; format may have changed")
		}
		t.Logf("sites available: %d", len(m.Sites))
	})
}

// TestLiveProviders runs the full episode-lookup -> video-link pipeline for
// each provider, without the retry wrapper so failures surface quickly.
func TestLiveProviders(t *testing.T) {
	providers := []Provider{
		NewMiruroProvider(),
		NewAllAnimeProvider(),
		NewAniWatchProvider(),
		NewYugenProvider(),
		NewHDRezkaProvider(),
		NewAniWorldProvider(),
	}

	for _, p := range providers {
		p := p
		t.Run(p.Name(), func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(context.Background(), perStepTimeout)
			defer cancel()
			info, err := p.GetEpisodeInfo(ctx, liveMediaID, liveEpisode, liveTitle)
			if err != nil {
				t.Fatalf("GetEpisodeInfo failed (search/lookup broken): %v", err)
			}
			if info == nil || info.EpisodeID == "" {
				t.Fatalf("GetEpisodeInfo returned no episode ID: %+v", info)
			}
			t.Logf("episode info: %+v", *info)

			ctx2, cancel2 := context.WithTimeout(context.Background(), perStepTimeout)
			defer cancel2()
			video, err := p.GetVideoLink(ctx2, info, liveQuality, liveSubOrDub)
			if err != nil {
				t.Fatalf("GetVideoLink failed (stream extraction broken): %v", err)
			}
			if video == nil || !strings.HasPrefix(video.VideoURL, "http") {
				t.Fatalf("GetVideoLink returned no usable URL: %+v", video)
			}
			t.Logf("video url: %s", video.VideoURL)

			checkStreamReachable(t, video)
		})
	}
}

// checkStreamReachable verifies the extracted stream URL actually responds.
// Reported as an error (not fatal) since some CDNs reject non-player clients.
func checkStreamReachable(t *testing.T, v *VideoData) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, v.VideoURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Range", "bytes=0-1023")
	if v.Referer != "" {
		req.Header.Set("Referer", v.Referer)
	}
	if v.Origin != "" {
		req.Header.Set("Origin", v.Origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Errorf("stream URL unreachable: %v", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		t.Errorf("stream URL returned HTTP %d", resp.StatusCode)
	}
}

func liveGet(t *testing.T, url string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), perStepTimeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HTTP %d from %s", resp.StatusCode, url)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return body
}
