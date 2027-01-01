package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

const requestYAML = `apiVersion: marketplace.kratix.io/v1alpha1
kind: NamespaceRequest
metadata:
  name: demo-ns
  namespace: kratix-workloads
`

const xrYAML = `apiVersion: platform.teknologi.io/v1alpha1
kind: XNamespace
metadata:
  name: demo-dev
  labels:
    teknologi.io/business-unit: platform
spec:
  parameters:
    name: demo
`

func stampFixture(t *testing.T, withTS bool) (*dynamicfake.FakeDynamicClient, stampConfig) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "object.yaml")
	out := filepath.Join(dir, "output")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in, []byte(requestYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "xnamespace.yaml"), []byte(xrYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	netpol := "apiVersion: networking.k8s.io/v1\nkind: NetworkPolicy\nmetadata:\n  name: np\n"
	if err := os.WriteFile(filepath.Join(out, "networkpolicy.yaml"), []byte(netpol), 0o644); err != nil {
		t.Fatal(err)
	}
	req := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "marketplace.kratix.io/v1alpha1", "kind": "NamespaceRequest",
		"metadata": map[string]interface{}{"name": "demo-ns", "namespace": hubNamespace},
	}}
	if withTS {
		req.SetAnnotations(map[string]string{tsAnnotation: "1700000000.000100"})
	}
	gvr := requestGVR("namespacerequests")
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{gvr: "RequestList"}, req)
	return dyn, stampConfig{inputPath: in, outputDir: out, wait: 50 * time.Millisecond, interval: 10 * time.Millisecond}
}

func TestStampAddsTheThreadIdToTheXROnly(t *testing.T) {
	dyn, cfg := stampFixture(t, true)
	if err := stamp(context.Background(), dyn, cfg); err != nil {
		t.Fatal(err)
	}
	xr, _ := os.ReadFile(filepath.Join(cfg.outputDir, "xnamespace.yaml"))
	if !strings.Contains(string(xr), tsAnnotation) || !strings.Contains(string(xr), "1700000000.000100") {
		t.Fatalf("XR not stamped:\n%s", xr)
	}
	if !strings.Contains(string(xr), "teknologi.io/business-unit: platform") || !strings.Contains(string(xr), "name: demo") {
		t.Fatalf("XR lost content:\n%s", xr)
	}
	np, _ := os.ReadFile(filepath.Join(cfg.outputDir, "networkpolicy.yaml"))
	if strings.Contains(string(np), "slack-ts") {
		t.Fatalf("non-XR document was stamped:\n%s", np)
	}
}

func TestStampTwiceChangesNothing(t *testing.T) {
	dyn, cfg := stampFixture(t, true)
	_ = stamp(context.Background(), dyn, cfg)
	first, _ := os.ReadFile(filepath.Join(cfg.outputDir, "xnamespace.yaml"))
	_ = stamp(context.Background(), dyn, cfg)
	second, _ := os.ReadFile(filepath.Join(cfg.outputDir, "xnamespace.yaml"))
	if string(first) != string(second) {
		t.Fatalf("not idempotent:\n%s\n---\n%s", first, second)
	}
}

func TestStampWithoutThreadWaitsThenWritesNothing(t *testing.T) {
	dyn, cfg := stampFixture(t, false)
	start := time.Now()
	if err := stamp(context.Background(), dyn, cfg); err != nil {
		t.Fatalf("a missing thread must not be an error: %v", err)
	}
	if time.Since(start) < cfg.wait {
		t.Fatal("did not wait for the thread id")
	}
	xr, _ := os.ReadFile(filepath.Join(cfg.outputDir, "xnamespace.yaml"))
	if string(xr) != xrYAML {
		t.Fatalf("XR changed without a thread id:\n%s", xr)
	}
}

func TestStampPicksUpAThreadThatArrivesLate(t *testing.T) {
	dyn, cfg := stampFixture(t, false)
	cfg.wait = 2 * time.Second
	go func() {
		time.Sleep(60 * time.Millisecond)
		patch := []byte(`{"metadata":{"annotations":{"` + tsAnnotation + `":"1700000000.000200"}}}`)
		_, _ = dyn.Resource(requestGVR("namespacerequests")).Namespace(hubNamespace).
			Patch(context.Background(), "demo-ns", "application/merge-patch+json", patch, metav1.PatchOptions{})
	}()
	if err := stamp(context.Background(), dyn, cfg); err != nil {
		t.Fatal(err)
	}
	xr, _ := os.ReadFile(filepath.Join(cfg.outputDir, "xnamespace.yaml"))
	if !strings.Contains(string(xr), "1700000000.000200") {
		t.Fatalf("late thread id not picked up:\n%s", xr)
	}
}

func TestStampWithoutAnXRIsANoOp(t *testing.T) {
	dyn, cfg := stampFixture(t, false)
	_ = os.Remove(filepath.Join(cfg.outputDir, "xnamespace.yaml"))
	start := time.Now()
	if err := stamp(context.Background(), dyn, cfg); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) >= cfg.wait {
		t.Fatal("must not wait when there is no XR to stamp")
	}
}

func TestRequestResourceFromKind(t *testing.T) {
	for kind, want := range map[string]string{
		"NamespaceRequest": "namespacerequests", "KeyVaultRequest": "keyvaultrequests",
		"StorageAccountRequest": "storageaccountrequests", "ResourceGroupRequest": "resourcegrouprequests",
		"TeamOnboardingRequest": "teamonboardingrequests",
	} {
		if got := requestResource("marketplace.kratix.io/v1alpha1", kind); got != requestGVR(want) {
			t.Errorf("%s -> %v, want %s", kind, got, want)
		}
	}
}

// --- live replies (workload side) ---

func TestPostLiveRepliesInTheThreadNamingTheXR(t *testing.T) {
	var calls []captured
	b, _ := fakeSlack(t, func(_ int, c captured, w http.ResponseWriter) {
		calls = append(calls, c)
		w.Write([]byte(`{"ok":true,"ts":"2"}`))
	})
	created := time.Unix(1700000300, 0)
	now := time.Unix(1700000192, 0) // 192 s after the thread's root
	if err := postLive(context.Background(), b, "CREQ", "1700000000.000100", "Namespace", "demo", "", created, now); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].path != "/chat.postMessage" {
		t.Fatalf("want one reply and no check mark yet: %+v", calls)
	}
	text, _ := calls[0].body["text"].(string)
	if calls[0].body["thread_ts"] != "1700000000.000100" || !strings.Contains(text, "3m12s") || !strings.Contains(text, "`demo`") {
		t.Fatalf("reply: %+v", calls[0].body)
	}
}

func TestPostLiveWithoutThreadIsStandalone(t *testing.T) {
	var calls []captured
	b, _ := fakeSlack(t, func(_ int, c captured, w http.ResponseWriter) {
		calls = append(calls, c)
		w.Write([]byte(`{"ok":true,"ts":"2"}`))
	})
	if err := postLive(context.Background(), b, "CREQ", "", "Namespace", "demo", "", time.Unix(0, 0), time.Unix(90, 0)); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].body["channel"] != "CREQ" {
		t.Fatalf("want one standalone message: %+v", calls)
	}
	if _, has := calls[0].body["thread_ts"]; has {
		t.Fatal("standalone message must not be threaded")
	}
}

// xrWithThread is an XR of one of the four watched kinds, in a thread.
func xrWithThread(kind, resource, name, ts string, ready bool) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "platform.teknologi.io/v1alpha1", "kind": kind,
		"metadata": map[string]interface{}{"name": name, "uid": "uid-" + name,
			"annotations": map[string]interface{}{tsAnnotation: ts}},
	}}
	if ready {
		_ = unstructured.SetNestedSlice(u.Object, []interface{}{map[string]interface{}{"type": "Ready", "status": "True"}}, "status", "conditions")
	}
	return u
}

func workloadClient(objs ...runtime.Object) *dynamicfake.FakeDynamicClient {
	kinds := map[schema.GroupVersionResource]string{}
	for _, gvr := range watchedResources {
		kinds[gvr] = "XList"
	}
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), kinds, objs...)
}

func TestLiveCheckMarkWaitsForTheWholeThread(t *testing.T) {
	var reactions int
	b, _ := fakeSlack(t, func(_ int, c captured, w http.ResponseWriter) {
		if c.path == "/reactions.add" {
			reactions++
		}
		w.Write([]byte(`{"ok":true}`))
	})
	ns := xrWithThread("XNamespace", "xnamespaces", "crew-dev", "1.1", true)
	kv := xrWithThread("XKeyVault", "xkeyvaults", "kvcrewdev", "1.1", false)
	other := xrWithThread("XResourceGroup", "xresourcegroups", "else", "9.9", true) // another thread
	dyn := workloadClient(ns, kv, other)

	markIfThreadComplete(context.Background(), b, dyn, "CREQ", "1.1", 2, "crew-dev")
	if reactions != 0 {
		t.Fatal("check mark set while one XR of the thread is not Ready")
	}
	// The second XR becomes Ready.
	_ = unstructured.SetNestedSlice(kv.Object, []interface{}{map[string]interface{}{"type": "Ready", "status": "True"}}, "status", "conditions")
	if _, err := dyn.Resource(schema.GroupVersionResource{Group: "platform.teknologi.io", Version: "v1alpha1", Resource: "xkeyvaults"}).Update(context.Background(), kv, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	markIfThreadComplete(context.Background(), b, dyn, "CREQ", "1.1", 2, "crew-dev")
	if reactions != 1 {
		t.Fatalf("want the check mark once all XRs are Ready, got %d", reactions)
	}
}

func TestLiveCheckMarkWithoutSizeCountsOne(t *testing.T) {
	if got := threadSize(map[string]string{}); got != 1 {
		t.Fatalf("missing size = %d, want 1", got)
	}
	if got := threadSize(map[string]string{threadSizeAnnotation: "x"}); got != 1 {
		t.Fatalf("invalid size = %d, want 1", got)
	}
	if got := threadSize(map[string]string{threadSizeAnnotation: "4"}); got != 4 {
		t.Fatalf("size = %d, want 4", got)
	}
	var reactions int
	b, _ := fakeSlack(t, func(_ int, c captured, w http.ResponseWriter) {
		if c.path == "/reactions.add" {
			reactions++
		}
		w.Write([]byte(`{"ok":true}`))
	})
	dyn := workloadClient(xrWithThread("XNamespace", "xnamespaces", "solo-dev", "5.5", true))
	markIfThreadComplete(context.Background(), b, dyn, "CREQ", "5.5", 1, "solo-dev")
	if reactions != 1 {
		t.Fatalf("a single request gets its check mark: %d", reactions)
	}
}

func TestLiveCheckMarkAlreadyThereOrFailingIsNotAnError(t *testing.T) {
	for _, slackErr := range []string{"already_reacted", "missing_scope"} {
		b, _ := fakeSlack(t, func(_ int, _ captured, w http.ResponseWriter) {
			w.Write([]byte(`{"ok":false,"error":"` + slackErr + `"}`))
		})
		dyn := workloadClient(xrWithThread("XNamespace", "xnamespaces", "solo-dev", "5.5", true))
		// Neither a second XR finishing together nor a missing scope may panic or
		// repeat anything: the function only logs.
		markIfThreadComplete(context.Background(), b, dyn, "CREQ", "5.5", 1, "solo-dev")
	}
}

func TestLiveCheckMarkNeedsAThread(t *testing.T) {
	b, calls := fakeSlack(t, func(_ int, _ captured, w http.ResponseWriter) { w.Write([]byte(`{"ok":true}`)) })
	markIfThreadComplete(context.Background(), b, workloadClient(), "CREQ", "", 1, "x")
	if *calls != 0 {
		t.Fatal("no thread id, no check mark")
	}
}

func TestStampThreadSizeIsCopiedNextToTheThreadId(t *testing.T) {
	dyn, cfg := stampFixture(t, true)
	patch := []byte(`{"metadata":{"annotations":{"` + threadSizeAnnotation + `":"4"}}}`)
	if _, err := dyn.Resource(requestGVR("namespacerequests")).Namespace(hubNamespace).
		Patch(context.Background(), "demo-ns", "application/merge-patch+json", patch, metav1.PatchOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := stamp(context.Background(), dyn, cfg); err != nil {
		t.Fatal(err)
	}
	xr, _ := os.ReadFile(filepath.Join(cfg.outputDir, "xnamespace.yaml"))
	if !strings.Contains(string(xr), threadSizeAnnotation+": \"4\"") || !strings.Contains(string(xr), tsAnnotation) {
		t.Fatalf("thread id and size must both be stamped:\n%s", xr)
	}
	// Idempotent with the size too.
	_ = stamp(context.Background(), dyn, cfg)
	again, _ := os.ReadFile(filepath.Join(cfg.outputDir, "xnamespace.yaml"))
	if string(again) != string(xr) {
		t.Fatalf("not idempotent:\n%s\n---\n%s", xr, again)
	}
}

func TestStampWithoutSizeStampsOnlyTheThreadId(t *testing.T) {
	dyn, cfg := stampFixture(t, true)
	if err := stamp(context.Background(), dyn, cfg); err != nil {
		t.Fatal(err)
	}
	xr, _ := os.ReadFile(filepath.Join(cfg.outputDir, "xnamespace.yaml"))
	if strings.Contains(string(xr), "thread-size") {
		t.Fatalf("no size on the request, none on the XR:\n%s", xr)
	}
}

func TestHandleXRUsesTheBotAndTheThreadId(t *testing.T) {
	notifying = sync.Map{}
	var calls []captured
	b, _ := fakeSlack(t, func(_ int, c captured, w http.ResponseWriter) {
		calls = append(calls, c)
		w.Write([]byte(`{"ok":true,"ts":"2"}`))
	})
	liveBot, liveChannel = b, "CREQ"
	t.Cleanup(func() { liveBot, liveChannel = nil, "" })

	gvr := schema.GroupVersionResource{Group: "platform.teknologi.io", Version: "v1alpha1", Resource: "xnamespaces"}
	xr := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "platform.teknologi.io/v1alpha1", "kind": "XNamespace",
		"metadata": map[string]interface{}{"name": "bot-dev", "uid": "bot-uid",
			"annotations": map[string]interface{}{tsAnnotation: "1700000000.000100"}},
		"status": map[string]interface{}{"conditions": []interface{}{
			map[string]interface{}{"type": "Ready", "status": "True"}}},
	}}
	client := workloadClient(xr)
	handleXR(client, gvr, xr)
	if len(calls) != 2 || calls[0].body["thread_ts"] != "1700000000.000100" {
		t.Fatalf("want a threaded reply and a reaction: %+v", calls)
	}
	got, _ := client.Resource(gvr).Get(context.Background(), "bot-dev", metav1.GetOptions{})
	if got.GetAnnotations()[notifiedAnnotation] != "true" {
		t.Fatal("XR not marked as notified")
	}
}
