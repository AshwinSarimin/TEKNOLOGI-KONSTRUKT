package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// slackBot talks to the Slack Web API with a bot token (scopes chat:write and
// reactions:write). It replaces the incoming webhook, which cannot thread,
// react or return a message ts. It is only used when SLACK_BOT_TOKEN is set.
type slackBot struct {
	token   string
	baseURL string
	http    *http.Client
	sleep   func(time.Duration)
}

const slackAPIBase = "https://slack.com/api"

func newSlackBot(token string) *slackBot {
	return &slackBot{
		token:   token,
		baseURL: slackAPIBase,
		http:    &http.Client{Timeout: 10 * time.Second},
		sleep:   time.Sleep,
	}
}

type slackResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	TS    string `json:"ts"`
}

// postMessage posts a root message and returns its ts.
func (b *slackBot) postMessage(ctx context.Context, channel, text string) (string, error) {
	return b.chatPost(ctx, map[string]any{"channel": channel, "text": text})
}

// postReply posts into the thread of threadTS and returns the reply's ts.
func (b *slackBot) postReply(ctx context.Context, channel, threadTS, text string) (string, error) {
	return b.chatPost(ctx, map[string]any{"channel": channel, "thread_ts": threadTS, "text": text})
}

// addReaction adds a reaction (name without colons, e.g. white_check_mark).
// An already_reacted answer counts as success.
func (b *slackBot) addReaction(ctx context.Context, channel, ts, name string) error {
	_, err := b.call(ctx, "reactions.add", map[string]any{"channel": channel, "timestamp": ts, "name": name})
	if err != nil && err.Error() == "slack reactions.add: already_reacted" {
		return nil
	}
	return err
}

func (b *slackBot) chatPost(ctx context.Context, payload map[string]any) (string, error) {
	r, err := b.call(ctx, "chat.postMessage", payload)
	if err != nil {
		return "", err
	}
	return r.TS, nil
}

// call sends one Web API request. HTTP 429 is retried once after Retry-After.
// Errors name the method and the Slack error code, never the token.
func (b *slackBot) call(ctx context.Context, method string, payload any) (slackResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return slackResponse{}, fmt.Errorf("slack %s: marshal: %w", method, err)
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.baseURL+"/"+method, bytes.NewReader(body))
		if err != nil {
			return slackResponse{}, fmt.Errorf("slack %s: request: %w", method, err)
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		req.Header.Set("Authorization", "Bearer "+b.token)
		resp, err := b.http.Do(req)
		if err != nil {
			return slackResponse{}, fmt.Errorf("slack %s: HTTP: %w", method, err)
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests && attempt == 0 {
			wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			if wait < 1 {
				wait = 1
			}
			if wait > 30 {
				wait = 30 // never block a watcher for long; the next resync retries
			}
			b.sleep(time.Duration(wait) * time.Second)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return slackResponse{}, fmt.Errorf("slack %s: HTTP %d", method, resp.StatusCode)
		}
		var r slackResponse
		if err := json.Unmarshal(raw, &r); err != nil {
			return slackResponse{}, fmt.Errorf("slack %s: decode: %w", method, err)
		}
		if !r.OK {
			return slackResponse{}, fmt.Errorf("slack %s: %s", method, r.Error)
		}
		return r, nil
	}
}
