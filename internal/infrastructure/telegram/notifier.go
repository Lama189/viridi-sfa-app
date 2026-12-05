package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

type Notifier struct {
	botToken string
	client   *http.Client
	logger   *slog.Logger
}

func NewNotifier(botToken string, logger *slog.Logger) *Notifier {
	return &Notifier{
		botToken: botToken,
		client:   &http.Client{Timeout: 5 * time.Second},
		logger:   logger,
	}
}

func (n *Notifier) SendNotification(ctx context.Context, chatID int64, text string) {
	if n.botToken == "" || chatID == 0 {
		return
	}

	payload, err := json.Marshal(map[string]any{
		"chat_id": chatID,
		"text":    text,
	})
	if err != nil {
		return
	}

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", n.botToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		n.logger.Warn("failed to send telegram notification", slog.Int64("chat_id", chatID), slog.Any("error", err))
		return
	}
	_ = resp.Body.Close()
}
