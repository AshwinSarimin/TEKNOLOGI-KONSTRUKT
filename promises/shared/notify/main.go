package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
)

const (
	k8sAPIBase = "https://kubernetes.default.svc:443"
	tokenPath  = "/var/run/secrets/kubernetes.io/serviceaccount/token"
	caPath     = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
)

func main() {
	// hub runs as the hub-watcher Deployment on the hub cluster — see hub.go.
	if os.Getenv("NOTIFY_MODE") == "hub" {
		runHub()
		return
	}

	// stamp runs as the last container of a pipeline on the hub — see stamp.go.
	if os.Getenv("NOTIFY_STAGE") == "stamp" {
		runStamp()
		return
	}

	// workload runs as the workload-watcher Deployment on the workload cluster.
	if os.Getenv("NOTIFY_MODE") == "workload" {
		runWatch()
		return
	}

	log.Fatal("set NOTIFY_MODE=hub, NOTIFY_MODE=workload or NOTIFY_STAGE=stamp")
}

// --- Watch (persistent controller, runs as a Deployment on the workload cluster) ---
//
// Replaces the old per-resource PostSync-hook Job: that Job was written fresh to
// /kratix/output on every pipeline run, but PostSync hooks aren't part of ArgoCD's
// sync-status/drift comparison, so a pipeline rerun with byte-identical output
// produced no new git commit and the hook silently never re-ran. This watches XR
// Ready conditions directly via the Kubernetes API instead, independent of git and
// ArgoCD's sync lifecycle entirely.

// notifiedAnnotation marks an XR as already notified, so a restart's initial list
// (which replays every currently-Ready object through the same handler) doesn't
// re-send Slack messages for resources that were already live before the watcher
// last started.
const notifiedAnnotation = "notify.platform.teknologi.io/notified"

// notifying guards against duplicate sends within a single process's lifetime.
// The annotation check alone isn't enough: two events for the same object can
// arrive back-to-back (e.g. Crossplane's own status updates right at the Ready
// transition) before either one's annotation-patch round-trips back through the
// watch, so both would read "not yet notified" and both would fire. Keyed by
// "<resource>/<UID>"; LoadOrStore makes the check-and-claim atomic and permits
// a new resource with the same name to notify after the previous one is deleted.
var notifying sync.Map

var watchedResources = []schema.GroupVersionResource{
	{Group: "platform.teknologi.io", Version: "v1alpha1", Resource: "xkeyvaults"},
	{Group: "platform.teknologi.io", Version: "v1alpha1", Resource: "xnamespaces"},
	{Group: "platform.teknologi.io", Version: "v1alpha1", Resource: "xstorageaccounts"},
	{Group: "platform.teknologi.io", Version: "v1alpha1", Resource: "xresourcegroups"},
}

// liveBot posts "live" into the request's Slack thread and sets the check mark.
// Set from SLACK_BOT_TOKEN in runWatch.
var (
	liveBot     *slackBot
	liveChannel string
)

func runWatch() {
	token := os.Getenv("SLACK_BOT_TOKEN")
	if token == "" {
		log.Fatal("workload-watcher: SLACK_BOT_TOKEN must be set")
	}
	liveChannel = os.Getenv("SLACK_CHANNEL_REQUESTS")
	if liveChannel == "" {
		log.Fatal("workload-watcher: SLACK_CHANNEL_REQUESTS must be set")
	}
	liveBot = newSlackBot(token)
	log.Println("workload-watcher: using the Slack bot token (threads)")
	cfg, err := rest.InClusterConfig()
	if err != nil {
		log.Fatalf("in-cluster config: %v", err)
	}
	dynClient, err := dynamic.NewForConfig(cfg)
	if err != nil {
		log.Fatalf("dynamic client: %v", err)
	}

	// Periodic resync retries transient Slack or annotation-patch failures.
	factory := dynamicinformer.NewDynamicSharedInformerFactory(dynClient, time.Minute)
	for _, gvr := range watchedResources {
		gvr := gvr
		informer := factory.ForResource(gvr).Informer()
		informer.AddEventHandler(cache.ResourceEventHandlerFuncs{
			AddFunc:    func(obj interface{}) { handleXR(dynClient, gvr, obj) },
			UpdateFunc: func(_, obj interface{}) { handleXR(dynClient, gvr, obj) },
		})
	}

	stopCh := make(chan struct{})
	factory.Start(stopCh)
	factory.WaitForCacheSync(stopCh)
	log.Println("workload-watcher: cache synced, watching for Ready transitions")

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	<-sigCh
	log.Println("workload-watcher: shutting down")
	close(stopCh)
}

func handleXR(dynClient dynamic.Interface, gvr schema.GroupVersionResource, obj interface{}) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return
	}
	if u.GetAnnotations()[notifiedAnnotation] == "true" {
		return
	}
	if !isReady(u) {
		return
	}

	name := u.GetName()
	resourceType := strings.TrimPrefix(u.GetKind(), "X")

	key := gvr.Resource + "/" + string(u.GetUID())
	if _, alreadyClaimed := notifying.LoadOrStore(key, true); alreadyClaimed {
		return
	}

	elapsed := time.Since(u.GetCreationTimestamp().Time).Round(time.Second)

	log.Printf("workload-watcher: %s/%s is Ready (elapsed: %s) — notifying", resourceType, name, elapsed)

	if liveBot == nil {
		log.Println("workload-watcher: no Slack bot configured — retrying later")
		notifying.Delete(key)
		return
	}
	err := postLive(context.Background(), liveBot, liveChannel, u.GetAnnotations()[tsAnnotation],
		resourceType, name, u.GetAnnotations()[summaryAnnotation], u.GetCreationTimestamp().Time, time.Now())
	if err != nil {
		log.Printf("WARNING: Slack notification failed for %s/%s: %v", resourceType, name, err)
		notifying.Delete(key)
		return
	}
	log.Printf("workload-watcher: Slack notification sent for %s/%s", resourceType, name)
	markIfThreadComplete(context.Background(), liveBot, dynClient, liveChannel,
		u.GetAnnotations()[tsAnnotation], threadSize(u.GetAnnotations()), name)
	if err := recordNotificationEvent(resourceType, name, elapsed); err != nil {
		log.Printf("WARNING: failed to record notification Event for %s/%s: %v", resourceType, name, err)
	}

	patch := []byte(fmt.Sprintf(`{"metadata":{"annotations":{%q:"true"}}}`, notifiedAnnotation))
	if _, err := dynClient.Resource(gvr).Patch(context.Background(), name, types.MergePatchType, patch, metav1.PatchOptions{}); err != nil {
		log.Printf("WARNING: failed to mark %s/%s as notified (may re-notify on restart): %v", resourceType, name, err)
		notifying.Delete(key)
	}
}

func isReady(u *unstructured.Unstructured) bool {
	conditions, found, err := unstructured.NestedSlice(u.Object, "status", "conditions")
	if err != nil || !found {
		return false
	}
	for _, c := range conditions {
		cond, ok := c.(map[string]interface{})
		if !ok {
			continue
		}
		if cond["type"] == "Ready" && cond["status"] == "True" {
			return true
		}
	}
	return false
}

// --- Durable notification record (runs on the workload cluster) ---

// recordNotificationEvent creates a core v1 Event after Slack accepts a
// "resource live" notification, leaving a queryable (`kubectl get events`) trace.
func recordNotificationEvent(resourceType, resourceName string, elapsed time.Duration) error {
	client, token, err := buildK8sClient()
	if err != nil {
		return fmt.Errorf("k8s client: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	event := map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Event",
		"metadata": map[string]interface{}{
			"generateName": "notify-resource-live-",
			"namespace":    "kratix-workloads",
		},
		"involvedObject": map[string]interface{}{
			"apiVersion": "platform.teknologi.io/v1alpha1",
			"kind":       resourceType,
			"name":       resourceName,
			"namespace":  "kratix-workloads",
		},
		"reason":         "ResourceLive",
		"message":        fmt.Sprintf("%s/%s became Ready after %s", resourceType, resourceName, elapsed),
		"type":           "Normal",
		"firstTimestamp": now,
		"lastTimestamp":  now,
		"count":          1,
		"source":         map[string]string{"component": "kratix-notify"},
	}
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, k8sAPIBase+"/api/v1/namespaces/kratix-workloads/events", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("POST event: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("k8s API returned %d creating event", resp.StatusCode)
	}
	log.Println("Notification Event recorded")
	return nil
}

func buildK8sClient() (*http.Client, string, error) {
	tokenBytes, err := os.ReadFile(tokenPath)
	if err != nil {
		return nil, "", fmt.Errorf("read SA token: %w", err)
	}
	caBytes, err := os.ReadFile(caPath)
	if err != nil {
		return nil, "", fmt.Errorf("read CA cert: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caBytes) {
		return nil, "", fmt.Errorf("failed to parse CA cert")
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: pool},
		},
	}
	return client, strings.TrimSpace(string(tokenBytes)), nil
}
