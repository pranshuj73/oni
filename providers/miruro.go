package providers

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pranshuj73/oni/logger"
)

// Ported from ani-cli's Miruro provider (pystardust/ani-cli, Nov 2026).
// Miruro pages embed their data as a JS object literal (unquoted keys,
// hoisted variables), so we extract fields with regexes rather than JSON.

const (
	miruroBase  = "https://miruro.cx"
	miruroAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:128.0) Gecko/20100101 Firefox/128.0"
)

var (
	miruroItemRe     = regexp.MustCompile(`\{id:"([^"]+)",external_ids:\{([^}]*)\}`)
	miruroAnilistRe  = regexp.MustCompile(`anilist:\["(\d+)"`)
	miruroOriginRe   = regexp.MustCompile(`Origin:"([^"]*)"`)
	miruroRefererRe  = regexp.MustCompile(`Referer:"([^"]*)"`)
	miruroStreamRe   = regexp.MustCompile(`\{url:"([^"]+)",format:"([a-z0-9]+)"`)
	miruroSubVarRe   = regexp.MustCompile(`subtitles:([A-Za-z_$][\w$]*)[,}]`)
	miruroEnSubRe    = regexp.MustCompile(`\{language:"en(?:-[^"]*|g)?",label:"[^"]*",file:"([^"]+)"[^}]*?default:(true|false)`)
	miruroResolution = regexp.MustCompile(`RESOLUTION=\d+x(\d+)`)
)

// MiruroProvider implements the miruro.cx provider
type MiruroProvider struct {
	client *http.Client
}

// NewMiruroProvider creates a new Miruro provider
func NewMiruroProvider() *MiruroProvider {
	return &MiruroProvider{
		client: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
				TLSHandshakeTimeout: 10 * time.Second,
			},
		},
	}
}

// Name returns the provider name
func (p *MiruroProvider) Name() string {
	return "miruro"
}

func (p *MiruroProvider) get(ctx context.Context, rawURL string, headers map[string]string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("User-Agent", miruroAgent)
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}
	s := string(body)
	if strings.Contains(s, "<title>Just a moment") {
		return "", fmt.Errorf("blocked by cloudflare (%s)", rawURL)
	}
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	return s, nil
}

// GetEpisodeInfo finds the Miruro show ID matching the AniList media ID.
func (p *MiruroProvider) GetEpisodeInfo(ctx context.Context, mediaID int, episodeNum int, title string) (*EpisodeInfo, error) {
	if cached, err := LoadProviderMapping(p.Name(), mediaID); err == nil && cached != nil && cached.ProviderID != "" {
		return &EpisodeInfo{ShowID: cached.ProviderID, EpisodeID: strconv.Itoa(episodeNum), EpisodeTitle: fmt.Sprintf("Episode %d", episodeNum)}, nil
	}

	page, err := p.get(ctx, miruroBase+"/search?q="+url.QueryEscape(title), nil)
	if err != nil {
		return nil, err
	}

	want := strconv.Itoa(mediaID)
	for _, m := range miruroItemRe.FindAllStringSubmatch(page, -1) {
		if a := miruroAnilistRe.FindStringSubmatch(m[2]); a != nil && a[1] == want {
			logger.Debug("Found miruro show", map[string]interface{}{"mediaID": mediaID, "miruroID": m[1]})
			_ = SaveProviderMapping(p.Name(), mediaID, m[1], title)
			return &EpisodeInfo{ShowID: m[1], EpisodeID: strconv.Itoa(episodeNum), EpisodeTitle: fmt.Sprintf("Episode %d", episodeNum)}, nil
		}
	}
	return nil, fmt.Errorf("no miruro result matched AniList ID %d for %q", mediaID, title)
}

// GetVideoLink extracts an HLS stream (plus English subtitles) for the episode.
func (p *MiruroProvider) GetVideoLink(ctx context.Context, episodeInfo *EpisodeInfo, quality string, subOrDub string) (*VideoData, error) {
	page, err := p.get(ctx, fmt.Sprintf("%s/watch/%s/x?ep=%s", miruroBase, episodeInfo.ShowID, episodeInfo.EpisodeID), nil)
	if err != nil {
		return nil, err
	}
	idx := strings.Index(page, "tracks:[")
	if idx < 0 {
		return nil, fmt.Errorf("no tracks found on miruro watch page (layout may have changed)")
	}
	hoisted := page[:idx]
	tracksPart := page[idx:]

	// Split into tracks: {track:"ssub"...}, {track:"sub"...}, {track:"dub"...}
	tracks := map[string]string{}
	for _, chunk := range strings.Split(tracksPart, `{track:"`)[1:] {
		if q := strings.IndexByte(chunk, '"'); q > 0 {
			if _, seen := tracks[chunk[:q]]; !seen {
				tracks[chunk[:q]] = chunk
			}
		}
	}

	wanted := []string{"ssub", "sub"}
	if subOrDub == "dub" {
		wanted = []string{"dub"}
	}

	for _, kind := range wanted {
		track, ok := tracks[kind]
		if !ok {
			continue
		}
		for _, prov := range strings.Split(track, `{provider:"`)[1:] {
			subs := p.englishSubs(prov, hoisted)
			for _, srv := range strings.Split(prov, `{server:"`)[1:] {
				origin := firstSub(miruroOriginRe, srv)
				referer := firstSub(miruroRefererRe, srv)
				if origin == "" && referer != "" {
					if u, err := url.Parse(referer); err == nil {
						origin = u.Scheme + "://" + u.Host
					}
				}
				for _, sm := range miruroStreamRe.FindAllStringSubmatch(srv, -1) {
					streamURL := unescapeJS(sm[1])
					if sm[2] == "hls" {
						playlist, err := p.get(ctx, streamURL, map[string]string{"Origin": origin, "Referer": referer})
						if err != nil || !strings.Contains(playlist, "#EXTM3U") {
							continue
						}
						streamURL = selectHLSVariant(playlist, streamURL, quality)
					}
					return &VideoData{VideoURL: streamURL, SubtitleURLs: subs, Referer: referer, Origin: origin}, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("no working %s stream found on miruro", subOrDub)
}

// englishSubs returns English subtitle URLs for a provider block, default first.
func (p *MiruroProvider) englishSubs(prov, hoisted string) []string {
	src := prov
	if v := firstSub(miruroSubVarRe, prov); v != "" {
		// Subtitles hoisted into a variable: v[0]={...},v[1]={...}
		re := regexp.MustCompile(`(?:^|[^\w$])` + regexp.QuoteMeta(v) + `\[\d+\]=(\{language:[^}]*\})`)
		var b strings.Builder
		for _, m := range re.FindAllStringSubmatch(hoisted, -1) {
			b.WriteString(m[1])
		}
		src = b.String()
	}
	var def, rest []string
	for _, m := range miruroEnSubRe.FindAllStringSubmatch(src, -1) {
		if m[2] == "true" {
			def = append(def, unescapeJS(m[1]))
		} else {
			rest = append(rest, unescapeJS(m[1]))
		}
	}
	return append(def, rest...)
}

// selectHLSVariant picks a variant from a master playlist matching quality
// ("1080", "720", ... or "best"). Falls back to the master URL.
func selectHLSVariant(playlist, masterURL, quality string) string {
	want, err := strconv.Atoi(strings.TrimSuffix(quality, "p"))
	if err != nil {
		return masterURL // "best": let the player pick the top variant
	}
	base, err := url.Parse(masterURL)
	if err != nil {
		return masterURL
	}
	sc := bufio.NewScanner(strings.NewReader(playlist))
	height := -1
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "#EXT-X-STREAM-INF:") {
			height = -1
			if m := miruroResolution.FindStringSubmatch(line); m != nil {
				height, _ = strconv.Atoi(m[1])
			}
			continue
		}
		if height == want && line != "" && !strings.HasPrefix(line, "#") {
			if ref, err := url.Parse(line); err == nil {
				return base.ResolveReference(ref).String()
			}
		}
	}
	return masterURL
}

func firstSub(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

var jsUnescaper = strings.NewReplacer(`/`, "/", `&`, "&", `=`, "=", `\/`, "/")

func unescapeJS(s string) string { return jsUnescaper.Replace(s) }
