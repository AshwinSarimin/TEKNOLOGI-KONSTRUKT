package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type captured struct {
	path string
	auth string
	body map[string]any
}

func fakeSlack(t *testing.T, handler func(n int, c captured, w http.ResponseWriter)) (*slackBot, *int) {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		handler(calls, captured{path: r.URL.Path, auth: r.Header.Get("Authorization"), body: body}, w)
	}))
	t.Cleanup(srv.Close)
	b := newSlackBot("xoxb-test-token")
	b.baseURL = srv.URL
	b.sleep = func(time.Duration) {}
	return b, &calls
}

func TestSlackPostMessageReturnsTS(t *testing.T) {
	var got captured
	b, _ := fakeSlack(t, func(_ int, c captured, w http.ResponseWriter) {
		got = c
		w.Write([]byte(`{"ok":true,"ts":"1700000000.000100"}`))
	})
	ts, err := b.postMessage(context.Background(), "C1", "hello")
	if err != nil || ts != "1700000000.000100" {
		t.Fatalf("ts=%q err=%v", ts, err)
	}
	if got.path != "/chat.postMessage" || got.auth != "Bearer xoxb-test-token" || got.body["channel"] != "C1" {
		t.Fatalf("unexpected request: %+v", got)
	}
	if _, has := got.body["thread_ts"]; has {
		t.Fatal("root message must not carry thread_ts")
	}
}

func TestSlackPostReplySendsThreadTS(t *testing.T) {
	var got captured
	b, _ := fakeSlack(t, func(_ int, c captured, w http.ResponseWriter) {
		got = c
		w.Write([]byte(`{"ok":true,"ts":"2"}`))
	})
	if _, err := b.postReply(context.Background(), "C1", "1700000000.000100", "reply"); err != nil {
		t.Fatal(err)
	}
	if got.body["thread_ts"] != "1700000000.000100" {
		t.Fatalf("thread_ts not sent: %+v", got.body)
	}
}

func TestSlackAddReaction(t *testing.T) {
	var got captured
	b, _ := fakeSlack(t, func(_ int, c captured, w http.ResponseWriter) {
		got = c
		w.Write([]byte(`{"ok":true}`))
	})
	if err := b.addReaction(context.Background(), "C1", "1.1", "white_check_mark"); err != nil {
		t.Fatal(err)
	}
	if got.path != "/reactions.add" || got.body["name"] != "white_check_mark" || got.body["timestamp"] != "1.1" {
		t.Fatalf("unexpected request: %+v", got)
	}
}

func TestSlackAlreadyReactedIsSuccess(t *testing.T) {
	b, _ := fakeSlack(t, func(_ int, _ captured, w http.ResponseWriter) {
		w.Write([]byte(`{"ok":false,"error":"already_reacted"}`))
	})
	if err := b.addReaction(context.Background(), "C1", "1.1", "white_check_mark"); err != nil {
		t.Fatalf("already_reacted must not be an error: %v", err)
	}
}

func TestSlackRetriesOnceOn429(t *testing.T) {
	b, calls := fakeSlack(t, func(n int, _ captured, w http.ResponseWriter) {
		if n == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"ok":true,"ts":"9"}`))
	})
	var slept time.Duration
	b.sleep = func(d time.Duration) { slept = d }
	ts, err := b.postMessage(context.Background(), "C1", "x")
	if err != nil || ts != "9" || *calls != 2 || slept != 2*time.Second {
		t.Fatalf("ts=%q err=%v calls=%d slept=%v", ts, err, *calls, slept)
	}
}

func TestSlackRetryAfterIsCapped(t *testing.T) {
	b, _ := fakeSlack(t, func(n int, _ captured, w http.ResponseWriter) {
		if n == 1 {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"ok":true,"ts":"9"}`))
	})
	var slept time.Duration
	b.sleep = func(d time.Duration) { slept = d }
	if _, err := b.postMessage(context.Background(), "C1", "x"); err != nil || slept != 30*time.Second {
		t.Fatalf("err=%v slept=%v, want 30s cap", err, slept)
	}
}

func TestSlackSecond429IsAnError(t *testing.T) {
	b, calls := fakeSlack(t, func(_ int, _ captured, w http.ResponseWriter) {
		w.WriteHeader(http.StatusTooManyRequests)
	})
	if _, err := b.postMessage(context.Background(), "C1", "x"); err == nil || *calls != 2 {
		t.Fatalf("want error after one retry, err=%v calls=%d", err, *calls)
	}
}

func TestSlackErrorNamesCodeNotToken(t *testing.T) {
	b, _ := fakeSlack(t, func(_ int, _ captured, w http.ResponseWriter) {
		w.Write([]byte(`{"ok":false,"error":"not_in_channel"}`))
	})
	_, err := b.postMessage(context.Background(), "C1", "x")
	if err == nil || !strings.Contains(err.Error(), "not_in_channel") {
		t.Fatalf("error should name the Slack code: %v", err)
	}
	if strings.Contains(err.Error(), "xoxb") {
		t.Fatalf("error leaks the token: %v", err)
	}
}

func TestStatusReplyAndMessages(t *testing.T) {
	if got := statusReply(statusStuck, "ImagePullBackOff"); !strings.Contains(got, "*stuck*") || !strings.Contains(got, "ImagePullBackOff") {
		t.Fatalf("stuck reply: %q", got)
	}
	if got := statusReply(statusLive, ""); strings.Contains(got, "\n") {
		t.Fatalf("no detail means one line: %q", got)
	}
	for _, s := range []string{statusReceived, statusRunning, statusWaitingForApproval, statusStuck, statusFailed, statusPushedToGit, statusLive} {
		if statusIcons[s] == "" {
			t.Fatalf("status %q has no icon", s)
		}
	}
	if got := buildRootText("KeyVaultRequest", "vault-dev-kv", "oidc:a@b.nl", "platform"); !strings.Contains(got, "vault-dev-kv") || !strings.Contains(got, "platform") {
		t.Fatalf("root text: %q", got)
	}
	if got := buildApprovalText("crew-dev-onboarding", "oidc:a@b.nl", "https://example.test/pull/1"); !strings.Contains(got, "<https://example.test/pull/1|") {
		t.Fatalf("approval text: %q", got)
	}
}
