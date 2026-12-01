package utils

import (
	"fmt"
	"html"
	"math/rand/v2"
	"strings"

	"istkharmusic/internal/config"

	"github.com/AshokShau/gotdbot"
)

// URLButton builds a URL inline button.
func URLButton(text, link string) gotdbot.InlineKeyboardButton {
	return url(text, link, gotdbot.ButtonStylePrimary{})
}

// CBButton builds a callback inline button with the given style.
func CBButton(text, data string, style gotdbot.ButtonStyle) gotdbot.InlineKeyboardButton {
	return cb(text, data, style)
}

func randomStyles() [3]gotdbot.ButtonStyle {
	st := [3]gotdbot.ButtonStyle{
		gotdbot.ButtonStylePrimary{},
		gotdbot.ButtonStyleSuccess{},
		gotdbot.ButtonStyleDanger{},
	}
	rand.Shuffle(len(st), func(i, j int) { st[i], st[j] = st[j], st[i] })
	return st
}

// ProgressBar renders a compact "01:51 ───────●─ -00:12" bar.
func ProgressBar(played, total int32) string {
	const slots = 7
	pos := 0
	if total > 0 && played > 0 {
		pos = int(int64(played) * slots / int64(total))
	}
	if pos < 0 {
		pos = 0
	}
	if pos > slots-1 {
		pos = slots - 1
	}
	var b strings.Builder
	for i := 0; i < slots; i++ {
		if i == pos {
			b.WriteString("●")
		} else {
			b.WriteString("─")
		}
	}
	rem := total - played
	if rem < 0 {
		rem = 0
	}
	return fmt.Sprintf("%s %s -%s", SecToMin(played), b.String(), SecToMin(rem))
}

// PanelButtons renders the compact now-playing keyboard with all existing controls.
func PanelButtons(mode string, played, total int32, autoplay bool) *gotdbot.ReplyMarkupInlineKeyboard {
	st := randomStyles()
	progress := cb(ProgressBar(played, total), "play_progress", gotdbot.ButtonStylePrimary{})

	resume := cb("▷", "play_resume", st[0])
	pause := cb("II", "play_pause", st[1])
	replay := cb("⟳", "play_replay", st[2])
	skip := cb("‣‣I", "play_skip", st[0])
	end := cb("▢", "play_stop", st[1])

	back := cb("-15s", "play_seek_back", st[2])
	fwd := cb("15s+", "play_seek_fwd", st[0])

	apText := "♫ " + SC("autoplay: off")
	apStyle := gotdbot.ButtonStyle(gotdbot.ButtonStyleDanger{})
	if autoplay {
		apText = "♫ " + SC("autoplay: on")
		apStyle = gotdbot.ButtonStyleSuccess{}
	}
	ap := cb(apText, "play_autoplay", apStyle)
	addPl := cb("➕ "+SC("playlist"), "play_add_to_list", gotdbot.ButtonStylePrimary{})

	return &gotdbot.ReplyMarkupInlineKeyboard{
		Rows: [][]gotdbot.InlineKeyboardButton{
			{progress},
			{resume, pause, replay, skip, end},
			{back, fwd},
			{ap},
			{addPl, CloseBtn},
		},
	}
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func formatDurationWords(sec int32) string {
	if sec <= 0 {
		return "0s"
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func formatRequester(user string) string {
	u := strings.TrimSpace(user)
	if u == "" || strings.EqualFold(u, AutoPlay) || strings.EqualFold(u, "autoplay") {
		return "Autoplay"
	}
	// Preserve HTML mention link (<a href="tg://user?id=...">Name</a>) if already formatted
	if strings.Contains(u, "<a ") && strings.Contains(u, "</a>") {
		return u
	}
	return html.EscapeString(u)
}

// NowPlayingHTML builds the compact double-blockquote now-playing panel.
func NowPlayingHTML(song *PlayerCache, status, extra string) string {
	title := html.EscapeString(shorten(song.Name, 36))
	if song.URL != "" {
		title = fmt.Sprintf("<a href='%s'>%s</a>", html.EscapeString(song.URL), title)
	}

	streamType := "🎵 " + SC("audio")
	if song.IsVideo {
		streamType = "🎬 " + SC("video")
	}

	header := status
	if strings.TrimSpace(header) == "" {
		header = SC("playback activated. | enjoy the music |")
	}

	var b strings.Builder
	fmt.Fprintf(&b, `<img src="%s"/>`, config.ImgOr(config.PlayImg, ""))
	fmt.Fprintf(&b, "<blockquote><b>%s</b></blockquote>", header)
	b.WriteString("<blockquote expandable>")
	fmt.Fprintf(&b, "▫️ <b>%s</b> : %s<br>", SC("melody"), title)
	fmt.Fprintf(&b, "▫️ <b>%s</b> : %s<br>", SC("length"), formatDurationWords(song.Duration))
	fmt.Fprintf(&b, "▫️ <b>%s</b> : %s<br>", SC("stream type"), streamType)
	fmt.Fprintf(&b, "▫️ <b>%s</b> : %s", SC("requested by"), formatRequester(song.User))
	if extra != "" {
		fmt.Fprintf(&b, "<br>✨ %s", html.EscapeString(extra))
	}
	b.WriteString("</blockquote>")
	return b.String()
}
