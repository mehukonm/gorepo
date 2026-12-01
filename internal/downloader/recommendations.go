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
	"errors"
	"fmt"
	"istkharmusic/internal/utils"
	"strings"
)

func GetRecommendations(ctx context.Context, targetURL string, limit int) ([]utils.GetUrlTrack, error) {
	if limit <= 0 {
		limit = 15
	}

	urlToUse := strings.TrimSpace(targetURL)
	if urlToUse == "" {
		return nil, errors.New("no track URL or query provided for recommendations")
	}

	if len(urlToUse) == 11 && !strings.ContainsAny(urlToUse, " /?:") {
		urlToUse = "https://www.youtube.com/watch?v=" + urlToUse
	}
	seedID := extractVideoID(urlToUse)
	seedTitle
