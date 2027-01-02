package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/yaml"
)

// --- stamp (NOTIFY_STAGE=stamp) ---
//
// Runs as the last container of a Promise pipeline on the hub. It copies the
// Slack thread id (annotation notify.platform.teknologi.io/slack-ts, set by the
// hub-watcher on the request) onto every XR the pipeline wrote to
// /kratix/output. The XR travels through Git to the workload cluster, where the
// workload watcher reads the annotation and replies in the same thread. The
// workload side never calls the hub.
//
// A missing thread must never block a request: if the annotation is still
// absent after the wait, nothing is written and the step exits 0.

const (
	kratixInput  = "/kratix/input/object.yaml"
	kratixOutput = "/kratix/output"
)

type stampConfig struct {
	inputPath string
	outputDir string
	wait      time.Duration
	interval  time.Duration
}

var docSeparator = regexp.MustCompile(`(?m)^---[ \t]*$`)

func runStamp() {
	cfg := stampConfig{inputPath: kratixInput, outputDir: kratixOutput, wait: 60 * time.Second, interval: 2 * time.Second}
	if v := os.Getenv("STAMP_WAIT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.wait = d
		}
	}
	restCfg, err := rest.InClusterConfig()
	if err != nil {
		log.Printf("WARNING: stamp: in-cluster config: %v (nothing stamped)", err)
		return
	}
	dyn, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		log.Printf("WARNING: stamp: dynamic client: %v (nothing stamped)", err)
		return
	}
	if err := stamp(context.Background(), dyn, cfg); err != nil {
		log.Printf("WARNING: stamp: %v (nothing stamped)", err)
	}
}

// isXR reports whether a document is a Crossplane composite of this platform.
func isXR(obj map[string]interface{}) bool {
	apiVersion, _ := obj["apiVersion"].(string)
	kind, _ := obj["kind"].(string)
	return strings.HasPrefix(apiVersion, "platform.teknologi.io/") && strings.HasPrefix(kind, "X")
}

type outputFile struct {
	path string
	docs []string
	xr   []bool
}

// findXRFiles reads every YAML file of the output and notes which documents are XRs.
func findXRFiles(dir string) ([]outputFile, bool, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, false, err
	}
	var files []outputFile
	any := false
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, false, err
		}
		f := outputFile{path: p}
		for _, doc := range docSeparator.Split(string(raw), -1) {
			var obj map[string]interface{}
			isx := false
			if strings.TrimSpace(doc) != "" && yaml.Unmarshal([]byte(doc), &obj) == nil && isXR(obj) {
				isx = true
				any = true
			}
			f.docs = append(f.docs, doc)
			f.xr = append(f.xr, isx)
		}
		files = append(files, f)
	}
	return files, any, nil
}

// summaryAnnotation carries one short line about the XR (its Azure name and
// resource group) to the workload cluster, where "live" prints it.
const summaryAnnotation = annotationPrefix + "summary"

// xrSummary builds that line from the XR document alone: the Azure name and the
// resource group the pipeline wrote into it. A kind without such a field (a
// Namespace is not an Azure resource) gets none, and "live" keeps its plain text.
func xrSummary(x *unstructured.Unstructured) string {
	field := func(path ...string) string {
		s, _, _ := unstructured.NestedString(x.Object, path...)
		return s
	}
	switch x.GetKind() {
	case "XKeyVault":
		return joinFacts(prefixed("Key Vault ", field("spec", "vaultName")), prefixed("resource group ", field("spec", "resourceGroupName")))
	case "XStorageAccount":
		return joinFacts(prefixed("Storage account ", field("spec", "storageAccountName")), prefixed("resource group ", field("spec", "resourceGroupName")))
	case "XResourceGroup":
		// The XR is named after the Azure resource group.
		return joinFacts(prefixed("Resource group ", x.GetName()), field("spec", "location"))
	}
	return ""
}

// requestResource derives the resource of a request from its kind
// (NamespaceRequest -> namespacerequests).
func requestResource(apiVersion, kind string) schema.GroupVersionResource {
	gv, _ := schema.ParseGroupVersion(apiVersion)
	return gv.WithResource(strings.ToLower(kind) + "s")
}

func stamp(ctx context.Context, dyn dynamic.Interface, cfg stampConfig) error {
	files, any, err := findXRFiles(cfg.outputDir)
	if err != nil {
		return fmt.Errorf("read output: %w", err)
	}
	if !any {
		log.Println("stamp: no XR in the output, nothing to do")
		return nil
	}

	raw, err := os.ReadFile(cfg.inputPath)
	if err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	var req map[string]interface{}
	if err := yaml.Unmarshal(raw, &req); err != nil {
		return fmt.Errorf("parse request: %w", err)
	}
	u := &unstructured.Unstructured{Object: req}
	gvr := requestResource(u.GetAPIVersion(), u.GetKind())

	ts, size := "", ""
	deadline := time.Now().Add(cfg.wait)
	for {
		obj, err := dyn.Resource(gvr).Namespace(u.GetNamespace()).Get(ctx, u.GetName(), metav1.GetOptions{})
		if err == nil {
			ts = obj.GetAnnotations()[tsAnnotation]
			size = obj.GetAnnotations()[threadSizeAnnotation]
		} else {
			log.Printf("stamp: get request %s: %v", u.GetName(), err)
		}
		if ts != "" {
			break
		}
		if !time.Now().Before(deadline) {
			log.Printf("stamp: no %s on %s after %s, continuing without a thread", tsAnnotation, u.GetName(), cfg.wait)
			return nil
		}
		time.Sleep(cfg.interval)
	}

	// What goes onto every XR: the thread id and, when the composer set it, the
	// size of the thread.
	wanted := map[string]string{tsAnnotation: ts}
	if size != "" {
		wanted[threadSizeAnnotation] = size
	}

	for _, f := range files {
		changed := false
		out := make([]string, len(f.docs))
		for i, doc := range f.docs {
			out[i] = doc
			if !f.xr[i] {
				continue
			}
			var obj map[string]interface{}
			if err := yaml.Unmarshal([]byte(doc), &obj); err != nil {
				return err
			}
			x := &unstructured.Unstructured{Object: obj}
			ann := x.GetAnnotations()
			if ann == nil {
				ann = map[string]string{}
			}
			want := map[string]string{}
			for k, v := range wanted {
				want[k] = v
			}
			if s := xrSummary(x); s != "" {
				want[summaryAnnotation] = s
			}
			same := true
			for k, v := range want {
				if ann[k] != v {
					same = false
					ann[k] = v
				}
			}
			if same {
				continue
			}
			x.SetAnnotations(ann)
			b, err := yaml.Marshal(x.Object)
			if err != nil {
				return err
			}
			out[i] = string(b)
			changed = true
		}
		if !changed {
			continue
		}
		if err := os.WriteFile(f.path, []byte(strings.Join(out, "---\n")), 0644); err != nil {
			return fmt.Errorf("write %s: %w", f.path, err)
		}
		log.Printf("stamp: thread id added to %s", filepath.Base(f.path))
	}
	return nil
}
