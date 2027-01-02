package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

func xrDoc(kind, name string, spec map[string]interface{}) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "platform.teknologi.io/v1alpha1",
		"kind":       kind,
		"metadata":   map[string]interface{}{"name": name},
		"spec":       spec,
	}}
}

func TestXRSummaryPerKind(t *testing.T) {
	cases := []struct {
		name string
		xr   *unstructured.Unstructured
		want string
	}{
		{"key vault", xrDoc("XKeyVault", "kv-kriza-dev", map[string]interface{}{
			"vaultName": "kvkrizadev6ad235d395", "resourceGroupName": "teknologi-eur1-dev-kriza-rg", "appName": "kriza"}),
			"Key Vault kvkrizadev6ad235d395 · resource group teknologi-eur1-dev-kriza-rg"},
		{"storage account", xrDoc("XStorageAccount", "sa-kriza-dev", map[string]interface{}{
			"storageAccountName": "tekkrizadevb3977190ddsa", "resourceGroupName": "teknologi-eur1-dev-kriza-rg"}),
			"Storage account tekkrizadevb3977190ddsa · resource group teknologi-eur1-dev-kriza-rg"},
		{"resource group is named after the Azure group", xrDoc("XResourceGroup", "teknologi-eur1-dev-kriza-rg", map[string]interface{}{
			"location": "westeurope"}),
			"Resource group teknologi-eur1-dev-kriza-rg · westeurope"},
		{"namespace has no Azure name: no summary", xrDoc("XNamespace", "kriza-dev", map[string]interface{}{
			"namespaceName": "kriza-dev", "environment": "dev"}), ""},
		{"key vault without the fields adds nothing", xrDoc("XKeyVault", "kv-x", map[string]interface{}{"appName": "x"}), ""},
		{"an unknown kind adds nothing", xrDoc("XSomethingElse", "x", map[string]interface{}{"vaultName": "v"}), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := xrSummary(c.xr); got != c.want {
				t.Fatalf("xrSummary = %q, want %q", got, c.want)
			}
		})
	}
}

const keyVaultXRYAML = `apiVersion: platform.teknologi.io/v1alpha1
kind: XKeyVault
metadata:
  name: kv-demo-dev
spec:
  appName: demo
  vaultName: kvdemodev0123456789
  resourceGroupName: teknologi-eur1-dev-demo-rg
`

func TestStampWritesTheSummaryOnTheXROnly(t *testing.T) {
	dyn, cfg := stampFixture(t, true)
	kvPath := filepath.Join(cfg.outputDir, "xkeyvault.yaml")
	if err := os.WriteFile(kvPath, []byte(keyVaultXRYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := stamp(context.Background(), dyn, cfg); err != nil {
		t.Fatal(err)
	}
	kv, _ := os.ReadFile(kvPath)
	// The YAML encoder may fold a long value over lines: compare the parsed value.
	var doc map[string]interface{}
	if err := yaml.Unmarshal(kv, &doc); err != nil {
		t.Fatal(err)
	}
	got := (&unstructured.Unstructured{Object: doc}).GetAnnotations()[summaryAnnotation]
	if got != "Key Vault kvdemodev0123456789 · resource group teknologi-eur1-dev-demo-rg" {
		t.Fatalf("key vault XR summary = %q:\n%s", got, kv)
	}
	ns, _ := os.ReadFile(filepath.Join(cfg.outputDir, "xnamespace.yaml"))
	if strings.Contains(string(ns), summaryAnnotation) {
		t.Fatalf("a namespace XR must not get a summary:\n%s", ns)
	}
	np, _ := os.ReadFile(filepath.Join(cfg.outputDir, "networkpolicy.yaml"))
	if strings.Contains(string(np), summaryAnnotation) {
		t.Fatalf("a non-XR document got a summary:\n%s", np)
	}
	// Idempotent: a second run changes nothing.
	if err := stamp(context.Background(), dyn, cfg); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(kvPath)
	if string(again) != string(kv) {
		t.Fatalf("not idempotent:\n%s\n---\n%s", kv, again)
	}
}

func TestStampSummaryIsStampedEvenWithoutAThreadSize(t *testing.T) {
	// The summary does not depend on the thread-size annotation of the request.
	dyn, cfg := stampFixture(t, true)
	kvPath := filepath.Join(cfg.outputDir, "xkeyvault.yaml")
	_ = os.WriteFile(kvPath, []byte(keyVaultXRYAML), 0o644)
	_ = stamp(context.Background(), dyn, cfg)
	kv, _ := os.ReadFile(kvPath)
	if strings.Contains(string(kv), threadSizeAnnotation) || !strings.Contains(string(kv), summaryAnnotation) {
		t.Fatalf("want a summary and no thread size:\n%s", kv)
	}
}

func TestPostLivePrintsTheSummaryUnderTheProvisionedLine(t *testing.T) {
	for _, ts := range []string{"1700000000.000100", ""} {
		var calls []captured
		b, _ := fakeSlack(t, func(_ int, c captured, w http.ResponseWriter) {
			calls = append(calls, c)
			w.Write([]byte(`{"ok":true,"ts":"2"}`))
		})
		summary := "Key Vault kvdemodev0123456789 · resource group teknologi-eur1-dev-demo-rg"
		if err := postLive(context.Background(), b, "CREQ", ts, "KeyVault", "kv-demo-dev", summary, time.Unix(1700000000, 0), time.Unix(1700000090, 0)); err != nil {
			t.Fatal(err)
		}
		text, _ := calls[0].body["text"].(string)
		lines := strings.Split(text, "\n")
		if len(lines) != 3 || !strings.Contains(lines[1], "provisioned in") || lines[2] != summary {
			t.Fatalf("ts %q: want status, provisioned line, summary; got %q", ts, text)
		}
	}
}

func TestPostLiveWithoutASummaryIsAsToday(t *testing.T) {
	var calls []captured
	b, _ := fakeSlack(t, func(_ int, c captured, w http.ResponseWriter) {
		calls = append(calls, c)
		w.Write([]byte(`{"ok":true,"ts":"2"}`))
	})
	if err := postLive(context.Background(), b, "CREQ", "1700000000.000100", "Namespace", "demo", "", time.Unix(0, 0), time.Unix(1700000090, 0)); err != nil {
		t.Fatal(err)
	}
	text, _ := calls[0].body["text"].(string)
	if n := len(strings.Split(text, "\n")); n != 2 {
		t.Fatalf("without a summary the reply keeps two lines, got %d: %q", n, text)
	}
}
