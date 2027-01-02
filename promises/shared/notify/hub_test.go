package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	clienttesting "k8s.io/client-go/testing"
)

type sent struct{ channel, threadTS, text string }

type fakeChat struct {
	msgs []sent
	n    int
}

func (f *fakeChat) postMessage(_ context.Context, channel, text string) (string, error) {
	f.n++
	f.msgs = append(f.msgs, sent{channel: channel, text: text})
	return "100." + string(rune('0'+f.n)), nil
}

func (f *fakeChat) postReply(_ context.Context, channel, ts, text string) (string, error) {
	f.msgs = append(f.msgs, sent{channel: channel, threadTS: ts, text: text})
	return "200", nil
}

func (f *fakeChat) replies() []sent {
	var r []sent
	for _, m := range f.msgs {
		if m.threadTS != "" {
			r = append(r, m)
		}
	}
	return r
}

var t0 = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

const (
	chReq = "CREQ"
	chApp = "CAPP"
)

func nsKind() hubRequestKind { return hubRequestKinds[0] }
func toKind() hubRequestKind { return hubRequestKinds[5] }

func request(kind, apiKind, name string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "marketplace.kratix.io/v1alpha1",
		"kind":       apiKind,
		"metadata": map[string]interface{}{
			"name": name, "namespace": hubNamespace, "uid": "uid-" + name,
			"annotations": map[string]interface{}{ownerAnnotation: "oidc:a@b.nl"},
			"labels":      map[string]interface{}{businessUnitLabel: "platform"},
		},
	}}
	_ = kind
	return u
}

func job(name, promise, resource string, created time.Time, cond string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "batch/v1", "kind": "Job",
		"metadata": map[string]interface{}{"name": name, "namespace": hubNamespace,
			"labels": map[string]interface{}{labelPromise: promise, labelResource: resource, labelWFType: "resource"}},
	}}
	u.SetCreationTimestamp(metav1.NewTime(created))
	if cond != "" {
		_ = unstructured.SetNestedSlice(u.Object, []interface{}{map[string]interface{}{"type": cond, "status": "True"}}, "status", "conditions")
	}
	return u
}

func pod(name, jobName, promise, resource string, created time.Time, waiting string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]interface{}{"name": name, "namespace": hubNamespace,
			"labels": map[string]interface{}{labelPromise: promise, labelResource: resource, labelWFType: "resource", "job-name": jobName}},
		"status": map[string]interface{}{"phase": "Pending"},
	}}
	u.SetCreationTimestamp(metav1.NewTime(created))
	if waiting != "" {
		_ = unstructured.SetNestedSlice(u.Object, []interface{}{map[string]interface{}{
			"state": map[string]interface{}{"waiting": map[string]interface{}{"reason": waiting}},
		}}, "status", "initContainerStatuses")
	}
	return u
}

func newTestWatcher(t *testing.T, objs ...runtime.Object) (*hubWatcher, *fakeChat, *dynamicfake.FakeDynamicClient) {
	t.Helper()
	listKinds := map[schema.GroupVersionResource]string{jobGVR: "JobList", podGVR: "PodList"}
	for _, k := range hubRequestKinds {
		listKinds[k.gvr] = "RequestList"
	}
	dyn := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), listKinds, objs...)
	chat := &fakeChat{}
	h := newHubWatcher(dyn, chat, hubConfig{requestsChannel: chReq, approvalsChannel: chApp, stuckAfter: 5 * time.Minute})
	h.now = func() time.Time { return t0 }
	return h, chat, dyn
}

// handleFresh re-reads the request first, as the informer would.
func handleFresh(t *testing.T, h *hubWatcher, dyn *dynamicfake.FakeDynamicClient, kind hubRequestKind, name string) {
	t.Helper()
	u, err := dyn.Resource(kind.gvr).Namespace(hubNamespace).Get(context.Background(), name, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	h.handle(context.Background(), kind, u)
}

func TestNewRequestGetsOneRootMessageAndStoredTS(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	h, chat, dyn := newTestWatcher(t, req)
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	roots := 0
	for _, m := range chat.msgs {
		if m.threadTS == "" {
			roots++
			if m.channel != chReq || !strings.Contains(m.text, "demo-ns") || !strings.Contains(m.text, "Requested by a@b.nl") || strings.Contains(m.text, "oidc:") {
				t.Fatalf("root message: %+v", m)
			}
		}
	}
	if roots != 1 {
		t.Fatalf("want 1 root message, got %d: %+v", roots, chat.msgs)
	}
	got, _ := dyn.Resource(nsKind().gvr).Namespace(hubNamespace).Get(context.Background(), "demo-ns", metav1.GetOptions{})
	if got.GetAnnotations()[tsAnnotation] == "" {
		t.Fatal("ts annotation not stored on the request")
	}
}

func TestRestartDoesNotPostASecondRoot(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	h, _, dyn := newTestWatcher(t, req)
	handleFresh(t, h, dyn, nsKind(), "demo-ns")

	chat2 := &fakeChat{}
	h2 := newHubWatcher(dyn, chat2, h.cfg) // new process, same cluster
	h2.now = h.now
	handleFresh(t, h2, dyn, nsKind(), "demo-ns")
	if len(chat2.msgs) != 0 {
		t.Fatalf("restart must not repost: %+v", chat2.msgs)
	}
}

func TestRunningReplyOnlyOnce(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	j := job("j1", "namespace", "demo-ns", t0, "")
	p := pod("p1", "j1", "namespace", "demo-ns", t0, "")
	h, chat, dyn := newTestWatcher(t, req, j, p)
	for i := 0; i < 3; i++ {
		handleFresh(t, h, dyn, nsKind(), "demo-ns")
	}
	r := chat.replies()
	if len(r) != 1 || !strings.Contains(r[0].text, "*running*") || r[0].channel != chReq {
		t.Fatalf("want one running reply, got %+v", r)
	}
}

func TestStuckPodAfterThresholdOnly(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	j := job("j1", "namespace", "demo-ns", t0.Add(-10*time.Minute), "")
	p := pod("p1", "j1", "namespace", "demo-ns", t0.Add(-2*time.Minute), "ImagePullBackOff")
	h, chat, dyn := newTestWatcher(t, req, j, p)
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	if r := chat.replies(); len(r) != 1 || !strings.Contains(r[0].text, "*running*") {
		t.Fatalf("pod younger than threshold must read as running: %+v", r)
	}
	h.now = func() time.Time { return t0.Add(10 * time.Minute) }
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	r := chat.replies()
	if len(r) != 2 || !strings.Contains(r[1].text, "*stuck*") || !strings.Contains(r[1].text, "ImagePullBackOff") {
		t.Fatalf("want one stuck reply after the running one: %+v", r)
	}
}

func TestFailedJobReply(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	j := job("j1", "namespace", "demo-ns", t0, "Failed")
	h, chat, dyn := newTestWatcher(t, req, j)
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	if r := chat.replies(); len(r) != 1 || !strings.Contains(r[0].text, "*failed*") {
		t.Fatalf("want a failed reply: %+v", r)
	}
}

func TestPushedToGitAndRerunDoesNotRepeat(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	done := job("j1", "namespace", "demo-ns", t0.Add(-time.Hour), "Complete")
	h, chat, dyn := newTestWatcher(t, req, done)
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	if r := chat.replies(); len(r) != 1 || !strings.Contains(r[0].text, "*pushed to Git*") {
		t.Fatalf("want pushed to Git: %+v", r)
	}
	// A Promise update starts a new Job for the finished request.
	rerun := job("j2", "namespace", "demo-ns", t0, "")
	if _, err := dyn.Resource(jobGVR).Namespace(hubNamespace).Create(context.Background(), rerun, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	if len(chat.replies()) != 1 {
		t.Fatalf("a re-run must not repeat the lifecycle: %+v", chat.replies())
	}
}

func TestJobsOfOtherRequestsAreIgnored(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	other := job("j9", "namespace", "other-ns", t0, "Failed")
	h, chat, dyn := newTestWatcher(t, req, other)
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	if len(chat.replies()) != 0 {
		t.Fatalf("job of another request leaked: %+v", chat.replies())
	}
}

func TestApprovalPostedOnceToApprovalsChannel(t *testing.T) {
	req := request("team-onboarding", "TeamOnboardingRequest", "crew-dev-onboarding")
	_ = unstructured.SetNestedField(req.Object, "Pending", "status", "approval", "state")
	_ = unstructured.SetNestedField(req.Object, "https://example.test/pull/7", "status", "approval", "url")
	// A pr-watcher job is running while the PR is open: approval must win.
	j := job("j1", "team-onboarding", "crew-dev-onboarding", t0, "")
	h, chat, dyn := newTestWatcher(t, req, j)
	handleFresh(t, h, dyn, toKind(), "crew-dev-onboarding")
	handleFresh(t, h, dyn, toKind(), "crew-dev-onboarding")

	approvals, waiting := 0, 0
	for _, m := range chat.msgs {
		if m.channel == chApp {
			approvals++
			if !strings.Contains(m.text, "https://example.test/pull/7") {
				t.Fatalf("approval message lacks the PR link: %q", m.text)
			}
		}
		if m.threadTS != "" && strings.Contains(m.text, "waiting for approval") && strings.Contains(m.text, "https://example.test/pull/7") {
			waiting++
		}
	}
	if approvals != 1 || waiting != 1 {
		t.Fatalf("want 1 approvals post and 1 thread reply, got %d and %d: %+v", approvals, waiting, chat.msgs)
	}
}

func TestOnlyNotifyAnnotationsArePatched(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	j := job("j1", "namespace", "demo-ns", t0, "Complete")
	h, _, dyn := newTestWatcher(t, req, j)
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	patches := 0
	for _, a := range dyn.Actions() {
		pa, ok := a.(clienttesting.PatchAction)
		if !ok {
			continue
		}
		patches++
		var body map[string]map[string]map[string]string
		if err := json.Unmarshal(pa.GetPatch(), &body); err != nil || len(body) != 1 || len(body["metadata"]) != 1 {
			t.Fatalf("patch must only touch metadata.annotations: %s (%v)", pa.GetPatch(), err)
		}
		for k := range body["metadata"]["annotations"] {
			if !strings.HasPrefix(k, annotationPrefix) {
				t.Fatalf("patch touches a non-notify annotation %q", k)
			}
		}
	}
	if patches == 0 {
		t.Fatal("expected annotation patches")
	}
}

func TestReconcileForJobFindsItsRequest(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	j := job("j1", "namespace", "demo-ns", t0, "Failed")
	h, chat, _ := newTestWatcher(t, req, j)
	h.reconcileFor(context.Background(), j)
	if r := chat.replies(); len(r) != 1 || !strings.Contains(r[0].text, "*failed*") {
		t.Fatalf("job event must reach its request: %+v", chat.replies())
	}
}

// --- Team onboarding children reply in the parent's thread ---

func kvKind() hubRequestKind { return hubRequestKinds[1] }

func parentRequest(ts string) *unstructured.Unstructured {
	p := request("team-onboarding", "TeamOnboardingRequest", "crew-dev-onboarding")
	if ts != "" {
		p.SetAnnotations(map[string]string{ownerAnnotation: "oidc:a@b.nl", tsAnnotation: ts})
	}
	return p
}

func childOf(parent *unstructured.Unstructured, kind, name string) *unstructured.Unstructured {
	c := request("keyvault", kind, name)
	c.SetOwnerReferences([]metav1.OwnerReference{{
		APIVersion: "marketplace.kratix.io/v1alpha1", Kind: "TeamOnboardingRequest",
		Name: parent.GetName(), UID: parent.GetUID(),
	}})
	return c
}

func TestChildJoinsTheParentThread(t *testing.T) {
	parent := parentRequest("300.1")
	child := childOf(parent, "KeyVaultRequest", "crew-dev-kv")
	done := job("j1", "keyvault", "crew-dev-kv", t0, "Complete")
	h, chat, dyn := newTestWatcher(t, parent, child, done)
	handleFresh(t, h, dyn, kvKind(), "crew-dev-kv")

	for _, m := range chat.msgs {
		if m.threadTS == "" {
			t.Fatalf("a child must not post a root message: %+v", m)
		}
	}
	r := chat.replies()
	if len(r) != 1 || r[0].threadTS != "300.1" || r[0].channel != chReq {
		t.Fatalf("want one reply in the parent's thread: %+v", r)
	}
	if !strings.Contains(r[0].text, "*pushed to Git*") || !strings.Contains(r[0].text, "`crew-dev-kv`") {
		t.Fatalf("the reply must name the child: %q", r[0].text)
	}
	got, _ := dyn.Resource(kvKind().gvr).Namespace(hubNamespace).Get(context.Background(), "crew-dev-kv", metav1.GetOptions{})
	if got.GetAnnotations()[tsAnnotation] != "300.1" {
		t.Fatalf("the child must carry the parent's thread id so the XR gets it: %v", got.GetAnnotations())
	}
}

func TestChildWaitsUntilTheParentHasAThread(t *testing.T) {
	parent := parentRequest("")
	child := childOf(parent, "KeyVaultRequest", "crew-dev-kv")
	done := job("j1", "keyvault", "crew-dev-kv", t0, "Complete")
	h, chat, dyn := newTestWatcher(t, parent, child, done)
	handleFresh(t, h, dyn, kvKind(), "crew-dev-kv")
	if len(chat.msgs) != 0 {
		t.Fatalf("nothing may be posted before the parent has a thread: %+v", chat.msgs)
	}
	for _, a := range dyn.Actions() {
		if _, ok := a.(clienttesting.PatchAction); ok {
			t.Fatal("nothing may be patched before the parent has a thread")
		}
	}
	// The parent gets its thread; the next resync joins the child.
	patch := []byte(`{"metadata":{"annotations":{"` + tsAnnotation + `":"300.2"}}}`)
	if _, err := dyn.Resource(toKind().gvr).Namespace(hubNamespace).Patch(context.Background(), "crew-dev-onboarding", "application/merge-patch+json", patch, metav1.PatchOptions{}); err != nil {
		t.Fatal(err)
	}
	handleFresh(t, h, dyn, kvKind(), "crew-dev-kv")
	if r := chat.replies(); len(r) != 1 || r[0].threadTS != "300.2" {
		t.Fatalf("the child must join once the parent has a thread: %+v", chat.msgs)
	}
}

func TestChildNeverPostsItsOwnRootWhenTheParentIsGone(t *testing.T) {
	gone := parentRequest("300.1") // not created in the cluster
	child := childOf(gone, "KeyVaultRequest", "crew-dev-kv")
	h, chat, dyn := newTestWatcher(t, child, job("j1", "keyvault", "crew-dev-kv", t0, "Complete"))
	handleFresh(t, h, dyn, kvKind(), "crew-dev-kv")
	if len(chat.msgs) != 0 {
		t.Fatalf("no root and no reply without a parent: %+v", chat.msgs)
	}
}

func TestChildSkipsRunningButReportsStuck(t *testing.T) {
	parent := parentRequest("300.1")
	child := childOf(parent, "KeyVaultRequest", "crew-dev-kv")
	j := job("j1", "keyvault", "crew-dev-kv", t0.Add(-10*time.Minute), "")
	p := pod("p1", "j1", "keyvault", "crew-dev-kv", t0.Add(-8*time.Minute), "ImagePullBackOff")
	h, chat, dyn := newTestWatcher(t, parent, child, j, p)
	handleFresh(t, h, dyn, kvKind(), "crew-dev-kv")
	r := chat.replies()
	if len(r) != 1 || !strings.Contains(r[0].text, "*stuck*") || !strings.Contains(r[0].text, "`crew-dev-kv`") {
		t.Fatalf("a stuck child is reported by name, and there is no running reply: %+v", r)
	}
}

func TestRunningNamesThePromiseAndPushedNamesThePlannedName(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	req.SetCreationTimestamp(metav1.NewTime(t0.Add(-3 * time.Minute)))
	_ = unstructured.SetNestedField(req.Object, "Namespace demo-dev scheduled for provisioning", "status", "message")
	running := job("j1", "namespace", "demo-ns", t0, "")
	h, chat, dyn := newTestWatcher(t, req, running, pod("p1", "j1", "namespace", "demo-ns", t0, ""))
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	if r := chat.replies(); len(r) != 1 || !strings.Contains(r[0].text, "*running*\nPromise namespace") {
		t.Fatalf("running reply should name the Promise: %+v", r)
	}
	// The job completes: the next reply carries the planned name and the time.
	done := job("j1", "namespace", "demo-ns", t0, "Complete")
	if _, err := dyn.Resource(jobGVR).Namespace(hubNamespace).Update(context.Background(), done, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	r := chat.replies()
	if len(r) != 2 || !strings.Contains(r[1].text, "*pushed to Git*\nPlanned name demo-dev · 3m0s after the request") {
		t.Fatalf("pushed reply should carry the planned name: %+v", r)
	}
}

func TestPushedToGitWithoutAMessageStaysAsToday(t *testing.T) {
	req := request("namespace", "NamespaceRequest", "demo-ns")
	h, chat, dyn := newTestWatcher(t, req, job("j1", "namespace", "demo-ns", t0, "Complete"))
	handleFresh(t, h, dyn, nsKind(), "demo-ns")
	if r := chat.replies(); len(r) != 1 || r[0].text != statusReply(statusPushedToGit, "") {
		t.Fatalf("a request without status.message keeps the plain reply: %+v", r)
	}
}

func TestChildRunningIsNotPosted(t *testing.T) {
	parent := parentRequest("300.1")
	child := childOf(parent, "KeyVaultRequest", "crew-dev-kv")
	h, chat, dyn := newTestWatcher(t, parent, child, job("j1", "keyvault", "crew-dev-kv", t0, ""),
		pod("p1", "j1", "keyvault", "crew-dev-kv", t0, ""))
	handleFresh(t, h, dyn, kvKind(), "crew-dev-kv")
	if len(chat.replies()) != 0 {
		t.Fatalf("a running child posts nothing: %+v", chat.replies())
	}
}
