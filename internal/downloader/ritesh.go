/*
  * IstkharMusic - Telegram Music Bot (by TEAM-ISTKHAR)
 *  Copyright (c) 2025-2026 Ashok Shau
 *
 *  Licensed under GNU GPL v3
 *  See https://github.com/TEAM-ISTKHAR/IstkharMusic
 */

package downloader

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"istkharmusic/internal/config"
	"istkharmusic/internal/utils"
)

const (
	riteshAudioTimeout = 300 * time.Second
	riteshVideoTimeout = 600 * time.Second
	riteshMinFileBytes = 10_000
	PlatformRitesh     = "riteshapi"
)

var riteshDlClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 4 * time.Minute,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
	},
	CheckRedirect: func(_ *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return nil
	},
}

var supportedPlatformDomains = []string{
	"instagram.com", "instagr.am", "tiktok.com", "twitter.com", "x.com", "facebook.com", "fb.watch", "fb.com",
	"threads.net", "snapchat.com", "reddit.com", "v.redd.it", "pinterest.com", "pin.it", "linkedin.com", "bsky.app",
	"tumblr.com", "douyin.com", "kuaishou.com", "triller.co", "likee.video", "likee.com", "weibo.com", "weibo.cn",
	"xiaohongshu.com", "9gag.com",
	"jiosaavn.com", "saavn.com", "soundcloud.com", "music.apple.com", "apple.co", "gaana.com", "deezer.com",
	"deezer.page.link", "resso.com", "tidal.com", "bandcamp.com", "mixcloud.com", "audiomack.com", "hearthis.at",
	"jamendo.com", "reverbnation.com", "audius.co", "boomplay.com", "anghami.com", "wynk.in", "hungama.com",
	"napster.com", "kugou.com", "kuwo.cn", "music.163.com", "iheart.com", "tunein.com", "pandora.com", "last.fm",
	"genius.com",
	"dailymotion.com", "dai.ly", "vimeo.com", "vk.com", "rumble.com", "streamable.com", "ok.ru", "coub.com",
	"nicovideo.jp", "odysee.com", "bitchute.com", "veoh.com", "rutube.ru", "ted.com", "archive.org", "youku.com",
	"iqiyi.com", "afreecatv.com", "trovo.live", "twitch.tv", "kick.com", "bilibili.com", "b23.tv", "mxplayer.in",
	"redbull.com", "newgrounds.com", "imdb.com",
	"imgur.com", "loom.com", "wistia.com", "flickr.com", "giphy.com", "tenor.com",
	"terabox.com", "teraboxapp.com", "1024tera.com",
}

func isSupportedPlatformURL(query string) bool {
	q := strings.TrimSpace(query)
	if !strings.HasPrefix(strings.ToLower(q), "http://") && !strings.HasPrefix(strings.ToLower(q), "https://") {
		return false
	}
	u, err := url.Parse(q)
	if err != nil || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, "youtube.com") || host == "youtu.be" {
		return false
	}
	for _, d := range supportedPlatformDomains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func riteshReady() bool {
	return strings.TrimSpace(config.ApiUrl) != "" && strings.TrimSpace(config.ApiKey) != ""
}

func riteshBase() string {
	base := strings.TrimRight(strings.TrimSpace(config.ApiUrl), "/")
	if base == "" {
		return "https://api.shrutibots.in"
	}
	return base
}

func redact(err error) error {
	if err == nil || config.ApiKey == "" {
		return err
	}
	msg := strings.ReplaceAll(err.Error(), config.ApiKey, "***")
	msg = strings.ReplaceAll(msg, url.QueryEscape(config.ApiKey), "***")
	return errors.New(msg)
}

func riteshGet(path string, q url.Values, out any) error {
	if !riteshReady() {
		return errors.New("api is not configured (API_URL / API_KEY)")
	}
	q.Set("api_key", config.ApiKey)
	resp, err := sendRequest(http.MethodGet, riteshBase()+path+"?"+q.Encode(), nil, nil)
	if err != nil {
		return redact(fmt.Errorf("api %s: %w", path, err))
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return redact(err)
	}
	if err = json.Unmarshal(body, out); err != nil && resp.StatusCode == http.StatusOK {
		return fmt.Errorf("api %s: bad response: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("api %s: HTTP %d", path, resp.StatusCode)
	}
	return nil
}

func parseClock(s string) int32 {
	parts := strings.Split(strings.TrimSpace(s), ":")
	var total int
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return 0
		}
		total = total*60 + n
	}
	return int32(total)
}

func ytURL(id string) string { return "https://www.youtube.com/watch?v=" + id }

func riteshSearch(query string, limit int) ([]utils.GetUrlTrack, error) {
	var resp struct {
		Result []struct {
			ID         string `json:"id"`
			Title      string `json:"title"`
			Duration   string `json:"duration"`
			Link       string `json:"link"`
			Thumbnails []struct {
				URL string `json:"url"`
			} `json:"thumbnails"`
		} `json:"result"`
	}
	if err := riteshGet("/search", url.Values{"q": {strings.TrimSpace(query)}, "limit": {strconv.Itoa(limit)}}, &resp); err != nil {
		return nil, err
	}
	var out []utils.GetUrlTrack
	for _, r := range resp.Result {
		if r.ID == "" || r.Title == "" {
			continue
		}
		thumb := ""
		if n := len(r.Thumbnails); n > 0 {
			thumb = r.Thumbnails[n-1].URL
		}
		link := r.Link
		if link == "" {
			link = ytURL(r.ID)
		}
		out = append(out, utils.GetUrlTrack{
			Title: r.Title, Id: r.ID, Url: link, Thumbnail: thumb,
			Duration: parseClock(r.Duration), Platform: utils.YouTube,
		})
	}
	if len(out) == 0 {
		return nil, errors.New("api search returned no tracks")
	}
	return out, nil
}
func riteshDetails(link string) (*utils.GetUrlTrack, error) {
	var r struct {
		Title       string `json:"title"`
		DurationMin string `json:"duration_min"`
		DurationSec int32  `json:"duration_sec"`
		Thumbnail   string `json:"thumbnail"`
		VidID       string `json:"vidid"`
		Link        string `json:"link"`
	}
	if err := riteshGet("/details", url.Values{"link": {strings.TrimSpace(link)}}, &r); err != nil {
		return nil, err
	}
	if r.Title == "" || r.VidID == "" {
		return nil, errors.New("api details returned no data")
	}
	dur := r.DurationSec
	if dur <= 0 {
		dur = parseClock(r.DurationMin)
	}
	u := r.Link
	if u == "" {
		u = ytURL(r.VidID)
	}
	return &utils.GetUrlTrack{Title: r.Title, Id: r.VidID, Url: u, Thumbnail: r.Thumbnail, Duration: dur, Platform: utils.YouTube}, nil
}

func riteshPlaylist(link string, limit int) ([]utils.GetUrlTrack, error) {
	var resp struct {
		Videos []struct {
			VidID       string `json:"vidid"`
			Title       string `json:"title"`
			DurationMin string `json:"duration_min"`
			DurationSec int32  `json:"duration_sec"`
			Thumbnail   string `json:"thumbnail"`
		} `json:"videos"`
	}
	if err := riteshGet("/playlist", url.Values{"link": {strings.TrimSpace(link)}, "limit": {strconv.Itoa(limit)}}, &resp); err != nil {
		return nil, err
	}
	var out []utils.GetUrlTrack
	for _, v := range resp.Videos {
		if v.VidID == "" || v.Title == "" {
			continue
		}
		dur := v.DurationSec
		if dur <= 0 {
			dur = parseClock(v.DurationMin)
		}
		out = append(out, utils.GetUrlTrack{Title: v.Title, Id: v.VidID, Url: ytURL(v.VidID), Thumbnail: v.Thumbnail, Duration: dur, Platform: utils.YouTube})
	}
	if len(out) == 0 {
		return nil, errors.New("api playlist returned no tracks")
	}
	return out, nil
}

type riteshExtract struct {
	Success     bool   `json:"success"`
	Platform    string `json:"platform"`
	ID          string `json:"id"`
	Title       string `json:"title"`
	Thumbnail   string `json:"thumbnail"`
	Duration    int32  `json:"duration"`
	MediaType   string `json:"media_type"`
	DownloadURL string `json:"download_url"`
	Error       string `json:"error"`
}

func riteshExtractMedia(link string) (*riteshExtract, error) {
	var r riteshExtract
	err := riteshGet("/api/platform/extract", url.Values{"url": {strings.TrimSpace(link)}}, &r)
	if err != nil && !r.Success {
		if r.Error != "" {
			return nil, fmt.Errorf("api extract failed: %s", r.Error)
		}
		return nil, err
	}
	if !r.Success || r.DownloadURL == "" {
		msg := r.Error
		if msg == "" {
			msg = "no download url"
		}
		return nil, fmt.Errorf("api extract failed: %s", msg)
	}
	if r.ID == "" {
		h := md5.Sum([]byte(link))
		r.ID = hex.EncodeToString(h[:8])
	}
	return &r, nil
}

func safeName(id string) string {
	id = sanitizeFilename(id)
	id = strings.ReplaceAll(id, " ", "_")
	if id == "" {
		id = generateUniqueName("")
	}
	if len(id) > 80 {
		id = id[:80]
	}
	return id
}

func cachedFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Size() >= riteshMinFileBytes
}

// fetchToFile streams rawURL into dest, following JSON download_url redirects if returned.
func fetchToFile(rawURL, dest string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return redact(err)
	}
	req.Header.Set("User-Agent", "IstkharMusic/1.0")
	req.Header.Set("X-API-Key", config.ApiKey)

	resp, err := riteshDlClient.Do(req)
	if err != nil {
		return redact(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if rerr != nil {
			return redact(rerr)
		}
		var payload struct {
			DownloadURL string `json:"download_url"`
			URL         string `json:"url"`
			Link        string `json:"link"`
			StreamURL   string `json:"stream_url"`
			Data        struct {
				DownloadURL string `json:"download_url"`
				URL         string `json:"url"`
				Link        string `json:"link"`
			} `json:"data"`
		}
		if jerr := json.Unmarshal(body, &payload); jerr == nil {
			nextURL := firstNonEmpty(payload.DownloadURL, payload.URL, payload.Link, payload.StreamURL, payload.Data.DownloadURL, payload.Data.URL, payload.Data.Link)
			if nextURL != "" && nextURL != rawURL {
				if strings.HasPrefix(nextURL, "/") {
					nextURL = riteshBase() + nextURL
				}
				return fetchToFile(nextURL, dest, timeout)
			}
		}
		return errors.New("api returned JSON without a valid download url")
	}
	if strings.Contains(ct, "text/html") {
		return errors.New("download returned an HTML page instead of media")
	}

	if err = os.MkdirAll(filepath.Dir(dest), defaultDownloadDirPerm); err != nil {
		return err
	}
	tmp := dest + ".part"
	if err = writeToFile(tmp, resp.Body); err != nil {
		_ = os.Remove(tmp)
		return redact(err)
	}
	st, err := os.Stat(tmp)
	if err != nil || st.Size() < riteshMinFileBytes {
		_ = os.Remove(tmp)
		return errors.New("download returned an empty or invalid file")
	}
	return os.Rename(tmp, dest)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func riteshDownloadID(id string, video bool) (string, error) {
	if !riteshReady() {
		return "", errors.New("api is not configured")
	}
	if id == "" {
		return "", errors.New("missing video id")
	}
	dtype, ext, timeout := "audio", ".mp3", riteshAudioTimeout
	if video {
		dtype, ext, timeout = "video", ".mp4", riteshVideoTimeout
	}
	dest := filepath.Join(config.DownloadsDir, safeName(id)+ext)
	if cachedFile(dest) {
		return dest, nil
	}

	videoURL := ytURL(id)
	candidates := []string{
		fmt.Sprintf("%s/download?%s", riteshBase(), url.Values{
			"url":     {videoURL},
			"type":    {dtype},
			"api_key": {config.ApiKey},
		}.Encode()),
		fmt.Sprintf("%s/download?%s", riteshBase(), url.Values{
			"url":     {videoURL},
			"dl_type": {dtype},
			"api_key": {config.ApiKey},
		}.Encode()),
		fmt.Sprintf("%s/song?%s", riteshBase(), url.Values{
			"url":     {videoURL},
			"type":    {dtype},
			"api_key": {config.ApiKey},
		}.Encode()),
	}

	var lastErr error
	for _, endpoint := range candidates {
		if err := fetchToFile(endpoint, dest, timeout); err == nil {
			return dest, nil
		} else {
			lastErr = err
		}
	}

	return "", fmt.Errorf("api %s download: %w", dtype, lastErr)
}

func riteshDownloadExtracted(link string, video bool) (string, error) {
	ex, err := riteshExtractMedia(link)
	if err != nil {
		return "", err
	}
	dl := ex.DownloadURL
	if strings.HasPrefix(dl, "/") {
		dl = riteshBase() + dl
	}
	if !strings.Contains(dl, "api_key=") && strings.HasPrefix(dl, riteshBase()) {
		sep := "?"
		if strings.Contains(dl, "?") {
			sep = "&"
		}
		dl += sep + "api_key=" + url.QueryEscape(config.ApiKey)
	}
	ext := ".mp3"
	if video || ex.MediaType == "video" {
		ext = ".mp4"
	}
	dest := filepath.Join(config.DownloadsDir, safeName(ex.ID)+ext)
	if cachedFile(dest) {
		return dest, nil
	}
	timeout := riteshAudioTimeout
	if ext == ".mp4" {
		timeout = riteshVideoTimeout
	}
	if err = fetchToFile(dl, dest, timeout); err != nil {
		return "", err
	}
	return dest, nil
}
