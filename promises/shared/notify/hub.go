package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
)

// --- hub-watcher (NOTIFY_MODE=hub) ---
//
// Runs as a Deployment on the hub. It watches the Promise request kinds and the
// Kratix pipeline Jobs and pods in kratix-workloads, and tells one Slack thread
// per request what is happening: received, running, waiting for approval,
// stuck, failed, pushed to Git. The workload-watcher adds "live" later, from
// the other cluster, using the ts annotation that travels through Git.
// See docs/superpowers/specs/2026-12-27-watchers-slack-threads-design.md.

const (
	hubNamespace = "kratix-workloads"

	annotationPrefix         = "notify.platform.teknologi.io/"
	tsAnnotation             = annotationPrefix + "slack-ts"
	lastStatusAnnotation     = annotationPrefix + "last-status"
	approvalPostedAnnotation = annotationPrefix + "approval-posted"
	// threadSizeAnnotation: how many XRs the thread waits for (set by the Team
	// onboarding composer on its children, copied onto the XR by the stamp step).
	threadSizeAnnotation = annotationPrefix + "thread-size"

	ownerAnnotation   = "teknologi.io/request-owner"
	businessUnitLabel = "teknologi.io/business-unit"

	labelPromise  = "kratix.io/promise-name"
	labelResource = "kratix.io/resource-name"
	labelWFType   = "kratix.io/workflow-type"
)

type hubRequestKind struct {
	gvr     schema.GroupVersionResource
	promise string
}

func requestGVR(plural string) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: "marketplace.kratix.io", Version: "v1alpha1", Resource: plural}
}

// hubRequestKinds maps each request kind to its Promise name, which is the
// kratix.io/promise-name label Kratix puts on the pipeline Jobs and pods.
var hubRequestKinds = []hubRequestKind{
	{requestGVR("namespacerequests"), "namespace"},
	{requestGVR("keyvaultrequests"), "keyvault"},
	{requestGVR("storageaccountrequests"), "storage-account"},
	{requestGVR("storageaccountterraformrequests"), "storage-account-terraform"},
	{requestGVR("resourcegrouprequests"), "resource-group"},
	{requestGVR("teamonboardingrequests"), "team-onboarding"},
}

var (
	jobGVR = schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "jobs"}
	podGVR = schema.GroupVersionResource{Version: "v1", Resource: "pods"}
)

// stuckWaiting are the container waiting reasons that do not fix themselves.
var stuckWaiting = map[string]bool{
	"ImagePullBackOff":           true,
	"ErrImagePull":               true,
	"InvalidImageName":           true,
	"CreateContainerConfigError": true,
	"CreateContainerError":       true,
}

type chatter interface {
	postMessage(ctx context.Context, channel, text string) (string, error)
	postReply(ctx context.Context, channel, threadTS, text string) (string, error)
}

type hubConfig struct {
	requestsChannel  string
	approvalsChannel string
	stuckAfter       time.Duration
}

// reqState is what this process knows about a request. It covers a failed
// annotation patch (no second root message) and is rebuilt from the
// annotations after a restart.
type reqState struct {
	ts, last, approval string
	// parent is the name of the TeamOnboardingRequest that created this request
	// ("" for a request of its own): it replies in the parent's thread.
	parent string
}

type hubWatcher struct {
	dyn   dynamic.Interface
	chat  chatter
	cfg   hubConfig
	now   func() time.Time
	mu    sync.Mutex
	state map[string]*reqState
}

func newHubWatcher(dyn dynamic.Interface, chat chatter, cfg hubConfig) *hubWatcher {
	return &hubWatcher{dyn: dyn, chat: chat, cfg: cfg, now: time.Now, state: map[string]*reqState{}}
}

// handle brings one request's Slack thread up to date. It is idempotent: it is
// called on every add, update, resync and every Job or pod event of the request.
func (h *hubWatcher) handle(ctx context.Context, kind hubRequestKind, u *unstructured.Unstructured) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if u.GetDeletionTimestamp() != nil {
		return
	}
	ann := u.GetAnnotations()
	uid := string(u.GetUID())
	st := h.state[uid]
	if st == nil {
		st = &reqState{ts: ann[tsAnnotation], last: ann[lastStatusAnnotation], approval: ann[approvalPostedAnnotation]}
		h.state[uid] = st
	}

	// 0. A child of a Team onboarding joins the parent's thread: it never posts a
	// root of its own. Without the parent's thread id it waits for the next resync.
	if owner := onboardingOwner(u); owner != "" {
		st.parent = owner
		if st.ts == "" {
			parentTS, err := h.parentThread(ctx, u, owner)
			if err != nil {
				log.Printf("hub-watcher: parent %s of %s: %v (will retry)", owner, u.GetName(), err)
				return
			}
			if parentTS == "" {
				return
			}
			st.ts = parentTS
		}
	}

	// 1. Root message, once per request.
	if st.ts == "" {
		root := buildRootText(u.GetKind(), u.GetName(), ann[ownerAnnotation], u.GetLabels()[businessUnitLabel], requestFacts(u)...)
		ts, err := h.chat.postMessage(ctx, h.cfg.requestsChannel, root)
		if err != nil {
			log.Printf("hub-watcher: root message for %s failed: %v", u.GetName(), err)
			return
		}
		st.ts = ts
	}
	if ann[tsAnnotation] != st.ts {
		if err := h.annotate(ctx, kind, u, map[string]string{tsAnnotation: st.ts}); err != nil {
			log.Printf("hub-watcher: storing ts on %s failed (will retry): %v", u.GetName(), err)
			return
		}
	}

	// 2. Status replies.
	status, detail := h.pipelineStatus(ctx, kind, u)
	if kind.promise == "team-onboarding" {
		if s, d, ok := h.approval(ctx, kind, u, st); ok {
			status, detail = s, d
		}
	}
	if status == "" || status == st.last {
		return
	}
	switch {
	case status == statusRunning && detail == "":
		detail = "Promise " + kind.promise
	case status == statusPushedToGit && detail == "":
		detail = pushedDetail(u, h.now())
	}
	if st.parent != "" {
		// The parent's thread already says the team is being created.
		if status == statusRunning {
			return
		}
		detail = childDetail(u.GetName(), detail)
	}
	// A Promise update re-runs finished pipelines: do not repeat the lifecycle.
	if st.last == statusPushedToGit && (status == statusRunning || status == statusWaitingForApproval) {
		return
	}
	if _, err := h.chat.postReply(ctx, h.cfg.requestsChannel, st.ts, statusReply(status, detail)); err != nil {
		log.Printf("hub-watcher: reply %q for %s failed: %v", status, u.GetName(), err)
		return
	}
	st.last = status
	if err := h.annotate(ctx, kind, u, map[string]string{lastStatusAnnotation: status}); err != nil {
		log.Printf("hub-watcher: storing last-status on %s failed: %v", u.GetName(), err)
	}
}

// approval handles Team onboarding: while the approval PR is pending, post it
// once to the approvals channel; the thread gets the same link as a reply.
func (h *hubWatcher) approval(ctx context.Context, kind hubRequestKind, u *unstructured.Unstructured, st *reqState) (string, string, bool) {
	state, _, _ := unstructured.NestedString(u.Object, "status", "approval", "state")
	url, _, _ := unstructured.NestedString(u.Object, "status", "approval", "url")
	switch {
	case state == "Rejected":
		return statusFailed, "The approval PR was closed without merging: " + url, true
	case state == "Pending" && url != "":
		if st.approval != url {
			msg := buildApprovalText(u.GetName(), u.GetAnnotations()[ownerAnnotation], url)
			if _, err := h.chat.postMessage(ctx, h.cfg.approvalsChannel, msg); err != nil {
				log.Printf("hub-watcher: approval message for %s failed: %v", u.GetName(), err)
				return "", "", false
			}
			st.approval = url
			if err := h.annotate(ctx, kind, u, map[string]string{approvalPostedAnnotation: url}); err != nil {
				log.Printf("hub-watcher: storing approval-posted on %s failed: %v", u.GetName(), err)
			}
		}
		return statusWaitingForApproval, fmt.Sprintf("<%s|Review the approval pull request> (also in the approvals channel)", url), true
	}
	return "", "", false
}

// pipelineStatus reads the newest pipeline Job of the request and its pods.
func (h *hubWatcher) pipelineStatus(ctx context.Context, kind hubRequestKind, u *unstructured.Unstructured) (string, string) {
	sel := labels.SelectorFromSet(labels.Set{
		labelPromise:  kind.promise,
		labelResource: u.GetName(),
		labelWFType:   "resource",
	}).String()
	jobs, err := h.dyn.Resource(jobGVR).Namespace(u.GetNamespace()).List(ctx, metav1.ListOptions{LabelSelector: sel})
	if err != nil {
		log.Printf("hub-watcher: list jobs for %s: %v", u.GetName(), err)
		return "", ""
	}
	var job *unstructured.Unstructured
	for i := range jobs.Items {
		j := &jobs.Items[i]
		if job == nil || j.GetCreationTimestamp().After(job.GetCreationTimestamp().Time) {
			job = j
		}
	}
	if job == nil {
		return "", ""
	}
	if jobCondition(job, "Failed") {
		return statusFailed, "Pipeline job `" + job.GetName() + "` failed. Check its pod logs."
	}
	if jobCondition(job, "Complete") {
		return statusPushedToGit, ""
	}
	pods, err := h.dyn.Resource(podGVR).Namespace(u.GetNamespace()).List(ctx, metav1.ListOptions{
		LabelSelector: sel + ",job-name=" + job.GetName(),
	})
	if err != nil {
		log.Printf("hub-watcher: list pods for %s: %v", u.GetName(), err)
		return statusRunning, ""
	}
	for i := range pods.Items {
		p := &pods.Items[i]
		if h.now().Sub(p.GetCreationTimestamp().Time) < h.cfg.stuckAfter {
			continue
		}
		if reason := stuckReason(p); reason != "" {
			return statusStuck, fmt.Sprintf("Pipeline pod `%s`: %s for more than %s.", p.GetName(), reason, h.cfg.stuckAfter)
		}
	}
	return statusRunning, ""
}

func jobCondition(job *unstructured.Unstructured, condType string) bool {
	conds, _, _ := unstructured.NestedSlice(job.Object, "status", "conditions")
	for _, c := range conds {
		m, ok := c.(map[string]interface{})
		if ok && m["type"] == condType && m["status"] == "True" {
			return true
		}
	}
	return false
}

// stuckReason returns why a pod cannot start, or "". Pipeline containers are
// init containers, so both lists are read.
func stuckReason(pod *unstructured.Unstructured) string {
	total := 0
	for _, field := range []string{"initContainerStatuses", "containerStatuses"} {
		statuses, _, _ := unstructured.NestedSlice(pod.Object, "status", field)
		total += len(statuses)
		for _, s := range statuses {
			m, ok := s.(map[string]interface{})
			if !ok {
				continue
			}
			reason, _, _ := unstructured.NestedString(m, "state", "waiting", "reason")
			if stuckWaiting[reason] {
				return reason
			}
		}
	}
	phase, _, _ := unstructured.NestedString(pod.Object, "status", "phase")
	if phase == "Pending" && total == 0 {
		return "Pending, not scheduled"
	}
	return ""
}

// annotate merge-patches only notify annotations onto the request.
func (h *hubWatcher) annotate(ctx context.Context, kind hubRequestKind, u *unstructured.Unstructured, kv map[string]string) error {
	body, err := json.Marshal(map[string]interface{}{"metadata": map[string]interface{}{"annotations": kv}})
	if err != nil {
		return err
	}
	_, err = h.dyn.Resource(kind.gvr).Namespace(u.GetNamespace()).Patch(ctx, u.GetName(), types.MergePatchType, body, metav1.PatchOptions{})
	return err
}

// reconcileFor re-evaluates the request a Job or pod belongs to.
func (h *hubWatcher) reconcileFor(ctx context.Context, obj interface{}) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok {
		return
	}
	l := u.GetLabels()
	if l[labelWFType] != "resource" {
		return
	}
	for _, kind := range hubRequestKinds {
		if kind.promise != l[labelPromise] {
			continue
		}
		req, err := h.dyn.Resource(kind.gvr).Namespace(u.GetNamespace()).Get(ctx, l[labelResource], metav1.GetOptions{})
		if err != nil {
			return
		}
		h.handle(ctx, kind, req)
		return
	}
}

// onboardingOwner returns the name of the TeamOnboardingRequest that owns u, or "".
func onboardingOwner(u *unstructured.Unstructured) string {
	for _, ref := range u.GetOwnerReferences() {
		if ref.Kind == "TeamOnboardingRequest" {
			return ref.Name
		}
	}
	return ""
}

// parentThread returns the Slack thread id stored on the parent request, "" when
// the hub-watcher has not posted its root yet.
func (h *hubWatcher) parentThread(ctx context.Context, u *unstructured.Unstructured, parent string) (string, error) {
	parentGVR := requestGVR("teamonboardingrequests")
	obj, err := h.dyn.Resource(parentGVR).Namespace(u.GetNamespace()).Get(ctx, parent, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	return obj.GetAnnotations()[tsAnnotation], nil
}

// childDetail names the child in a reply of the parent's thread.
func childDetail(name, detail string) string {
	if detail == "" {
		return "`" + name + "`"
	}
	return "`" + name + "`: " + detail
}

func runHub() {
	token := os.Getenv("SLACK_BOT_TOKEN")
	cfg := hubConfig{
		requestsChannel:  os.Getenv("SLACK_CHANNEL_REQUESTS"),
		approvalsChannel: os.Getenv("SLACK_CHANNEL_APPROVALS"),
		stuckAfter:       5 * time.Minute,
	}
	if token == "" || cfg.requestsChannel == "" || cfg.approvalsChannel == "" {
		log.Fatal("hub-watcher: SLACK_BOT_TOKEN, SLACK_CHANNEL_REQUESTS and SLACK_CHANNEL_APPROVALS must be set")
	}
	if v := os.Getenv("STUCK_AFTER"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			log.Fatalf("hub-watcher: STUCK_AFTER %q: %v", v, err)
		}
		cfg.stuckAfter = d
	}
	restCfg, err := rest.InClusterConfig()
	if err != nil {
		log.Fatalf("in-cluster config: %v", err)
	}
	dyn, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		log.Fatalf("dynamic client: %v", err)
	}
	h := newHubWatcher(dyn, newSlackBot(token), cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// The resync re-delivers every object each minute: it is also the clock
	// that lets a pod cross the "stuck" threshold without a new event.
	factory := dynamicinformer.NewFilteredDynamicSharedInformerFactory(dyn, time.Minute, hubNamespace, nil)
	for _, kind := range hubRequestKinds {
		kind := kind
		factory.ForResource(kind.gvr).Informer().AddEventHandler(cache.ResourceEventHandlerFuncs{
			AddFunc: func(obj interface{}) {
				if u, ok := obj.(*unstructured.Unstructured); ok {
					h.handle(ctx, kind, u)
				}
			},
			UpdateFunc: func(_, obj interface{}) {
				if u, ok := obj.(*unstructured.Unstructured); ok {
					h.handle(ctx, kind, u)
				}
			},
		})
	}
	for _, gvr := range []schema.GroupVersionResource{jobGVR, podGVR} {
		factory.ForResource(gvr).Informer().AddEventHandler(cache.ResourceEventHandlerFuncs{
			AddFunc:    func(obj interface{}) { h.reconcileFor(ctx, obj) },
			UpdateFunc: func(_, obj interface{}) { h.reconcileFor(ctx, obj) },
		})
	}
	factory.Start(ctx.Done())
	factory.WaitForCacheSync(ctx.Done())
	log.Println("hub-watcher: cache synced, watching requests and pipeline pods")

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	<-sigCh
	log.Println("hub-watcher: shutting down")
}
