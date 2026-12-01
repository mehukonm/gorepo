package messaging

import (
	"fmt"
	"html"
	"sync"
	"time"

	"istkharmusic/internal/cache"
	"istkharmusic/internal/utils"

	td "github.com/AshokShau/gotdbot"
)

var (
	livePanelMu     sync.Mutex
	livePanelCancel = make(map[int64]chan struct{})
)

func stopLivePanel(chatID int64) {
	livePanelMu.Lock()
	defer livePanelMu.Unlock()
	if ch, ok := livePanelCancel[chatID]; ok {
		close(ch)
		delete(livePanelCancel, chatID)
	}
}

func startLivePanelUpdater(c *td.Client, chatID, msgID int64, song *utils.PlayerCache) {
	if song == nil || song.Duration <= 0 {
		return
	}
	stopLivePanel(chatID)

	stopCh := make(chan struct{})
	livePanelMu.Lock()
	livePanelCancel[chatID] = stopCh
	livePanelMu.Unlock()

	go func() {
		ticker := time.NewTicker(4 * time.Second)
		defer ticker.Stop()

		elapsed := int32(0)
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				current := cache.ChatCache.GetPlayingTrack(chatID)
				if current == nil || current.TrackID != song.TrackID {
					stopLivePanel(chatID)
					return
				}

				elapsed += 4
				if elapsed >= song.Duration {
					elapsed = song.Duration
				}

				markup := utils.PanelButtons("play", elapsed, song.Duration, cache.ChatCache.GetAutoplay(chatID))
				_, err := c.EditMessageReplyMarkup(chatID, msgID, &td.EditMessageReplyMarkupOpts{
					ReplyMarkup: markup,
				})
				if err != nil {
					// Message deleted or paused/stopped
					return
				}

				if elapsed >= song.Duration {
					stopLivePanel(chatID)
					return
				}
			}
		}
	}()
}

// SendRich sends a rich (image + text + buttons) message to a chat.
func SendRich(c *td.Client, chatID int64, htmlText string, markup *td.ReplyMarkupInlineKeyboard) (*td.Message, error) {
	ph, err := c.SendMessage(chatID, "✨", nil)
	if err != nil {
		return nil, err
	}
	rich := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: htmlText}}
	if _, err = c.EditRichMessage(chatID, ph.Id, rich, &td.EditRichMessageOpts{ReplyMarkup: markup}); err == nil {
		return ph, nil
	}
	msg, err2 := ph.ReplyRichMessage(c, rich, &td.SendMessageOpts{ReplyMarkup: markup})
	_ = ph.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
	if err2 != nil {
		return nil, err2
	}
	return msg, nil
}

// SendPanel replaces the progress message with the premium now-playing panel.
func SendPanel(c *td.Client, anchor *td.Message, song *utils.PlayerCache, explicitSilent bool) (*td.Message, error) {
	if anchor == nil || anchor.Id == 0 {
		return nil, nil
	}
	if Silent(anchor.ChatId, explicitSilent) {
		_ = anchor.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
		return nil, nil
	}

	status := utils.SC("playback activated. | enjoy the music |")
	markup := utils.PanelButtons("play", 0, song.Duration, cache.ChatCache.GetAutoplay(anchor.ChatId))
	rich := &td.InputRichMessage{Source: &td.RichMessageSourceHtml{Text: utils.NowPlayingHTML(song, status, "")}}

	msg, err := anchor.ReplyRichMessage(c, rich, &td.SendMessageOpts{ReplyMarkup: markup})
	if err == nil {
		_ = anchor.Delete(c, &td.DeleteMessagesOpts{Revoke: true})
		startLivePanelUpdater(c, anchor.ChatId, msg.Id, song)
		return msg, nil
	}

	plain := fmt.Sprintf("<b>%s</b>\n\n<b>%s:</b> <a href='%s'>%s</a>\n<b>%s:</b> %s\n<b>%s:</b> %s",
		status, utils.SC("melody"), html.EscapeString(song.URL), html.EscapeString(song.Name),
		utils.SC("length"), utils.SecToMin(song.Duration), utils.SC("requested by"), html.EscapeString(song.User))
	edited, err := anchor.EditText(c, plain, &td.EditMessageTextOpts{
		ParseMode:             "HTML",
		ReplyMarkup:           utils.ControlButtons("play"),
		DisableWebPagePreview: true,
	})
	if err == nil && edited != nil {
		startLivePanelUpdater(c, anchor.ChatId, edited.Id, song)
	}
	return edited, err
}
