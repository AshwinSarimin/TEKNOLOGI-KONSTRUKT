package main

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
)

// postLive tells Slack that a resource is live. With a thread id (ts, copied
// from the request through Git by the stamp step) it replies in that thread,
// naming the resource: one thread can hold several XRs (Team onboarding).
// Without one it posts a standalone message: a missing thread never blocks the
// notification. The check mark is a separate step (markIfThreadComplete).
//
// summary is the line the stamp step put on the XR (its Azure name and resource
// group); it is printed under the "provisioned in" line, and left out when empty
// (an XR stamped before this existed, or a kind without one).
func postLive(ctx context.Context, bot *slackBot, channel, ts, resourceType, name, summary string, created, now time.Time) error {
	withSummary := func(detail string) string {
		if summary == "" {
			return detail
		}
		return detail + "\n" + summary
	}
	if ts == "" {
		elapsed := now.Sub(created).Round(time.Second)
		_, err := bot.postMessage(ctx, channel,
			statusReply(statusLive, withSummary(fmt.Sprintf("%s `%s` provisioned in %s", resourceType, name, elapsed))))
		return err
	}
	since := created
	if secs, err := strconv.ParseInt(strings.SplitN(ts, ".", 2)[0], 10, 64); err == nil {
		since = time.Unix(secs, 0)
	}
	elapsed := now.Sub(since).Round(time.Second)
	_, err := bot.postReply(ctx, channel, ts, statusReply(statusLive, withSummary(fmt.Sprintf("`%s` provisioned in %s", name, elapsed))))
	return err
}

// threadSize is the number of XRs the thread waits for: the annotation the
// Team onboarding composer puts on its children, 1 when there is none.
func threadSize(annotations map[string]string) int {
	if n, err := strconv.Atoi(annotations[threadSizeAnnotation]); err == nil && n > 0 {
		return n
	}
	return 1
}

// threadComplete reports whether at least `size` XRs carrying the thread id ts
// are Ready. It lists the XRs of this cluster only: no call to the hub.
func threadComplete(ctx context.Context, dyn dynamic.Interface, ts string, size int) (bool, error) {
	ready := 0
	for _, gvr := range watchedResources {
		list, err := dyn.Resource(gvr).List(ctx, metav1.ListOptions{})
		if err != nil {
			return false, err
		}
		for i := range list.Items {
			if list.Items[i].GetAnnotations()[tsAnnotation] == ts && isReady(&list.Items[i]) {
				ready++
			}
		}
	}
	return ready >= size, nil
}

// markIfThreadComplete adds the check mark to the root message once every XR of
// the thread is live. A failure is logged and never repeats a reply.
func markIfThreadComplete(ctx context.Context, bot *slackBot, dyn dynamic.Interface, channel, ts string, size int, name string) {
	if ts == "" {
		return
	}
	complete, err := threadComplete(ctx, dyn, ts, size)
	if err != nil {
		log.Printf("WARNING: counting the XRs of the thread of %s failed: %v", name, err)
		return
	}
	if !complete {
		return
	}
	if err := bot.addReaction(ctx, channel, ts, "white_check_mark"); err != nil {
		log.Printf("WARNING: check mark on %s failed: %v", name, err)
	}
}
