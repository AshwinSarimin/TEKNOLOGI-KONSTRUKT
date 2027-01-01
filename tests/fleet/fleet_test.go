// Package fleet checks the Flux fleet offline: it renders the tenant ResourceSet
// (gitops/fleet/tenants/infra.yaml) with each cluster's input provider the way the
// Flux Operator does (Go text/template, << >> delimiters), then checks that every
// generated path exists and every dependsOn names a Kustomization that exists.
//
// Run: go test ./... (from tests/fleet).
package fleet

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"sigs.k8s.io/yaml"
)

const root = "../.."

var clusters = []string{"hub", "workload"}

type kustomization struct {
	Kind     string `json:"kind"`
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec struct {
		Path      string `json:"path"`
		SourceRef struct {
			Name string `json:"name"`
		} `json:"sourceRef"`
		DependsOn []struct {
			Name string `json:"name"`
		} `json:"dependsOn"`
	} `json:"spec"`
}

func readYAML(t *testing.T, path string, v interface{}) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// render runs the ResourceSet template with the cluster's inputs. The operator exposes
// the inputs as `inputs`; plain text/template needs the root variable for that.
func render(t *testing.T, cluster string) []kustomization {
	t.Helper()
	var rs struct {
		Spec struct {
			ResourcesTemplate string `json:"resourcesTemplate"`
		} `json:"spec"`
	}
	var rsp struct {
		Spec struct {
			DefaultValues map[string]interface{} `json:"defaultValues"`
		} `json:"spec"`
	}
	readYAML(t, "gitops/fleet/tenants/infra.yaml", &rs)
	readYAML(t, "gitops/fleet/clusters/"+cluster+"/cluster-infra-rsp.yaml", &rsp)

	src := strings.ReplaceAll(rs.Spec.ResourcesTemplate, "inputs.", "$.inputs.")
	tmpl, err := template.New("infra").Delims("<<", ">>").Option("missingkey=error").Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, map[string]interface{}{"inputs": rsp.Spec.DefaultValues}); err != nil {
		t.Fatalf("%s: render: %v", cluster, err)
	}
	var ks []kustomization
	for _, doc := range strings.Split(out.String(), "\n---\n") {
		if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(doc), "---")) == "" {
			continue
		}
		var k kustomization
		if err := yaml.Unmarshal([]byte(doc), &k); err != nil {
			t.Fatalf("%s: rendered YAML: %v\n%s", cluster, err, doc)
		}
		ks = append(ks, k)
	}
	return ks
}

// clusterKustomizations are the Flux Kustomizations written directly in the cluster folder.
func clusterKustomizations(t *testing.T, cluster string) []kustomization {
	t.Helper()
	dir := filepath.Join(root, "gitops/fleet/clusters", cluster)
	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var ks []kustomization
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, doc := range strings.Split(string(b), "\n---\n") {
			var k kustomization
			if err := yaml.Unmarshal([]byte(doc), &k); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			if k.Kind == "Kustomization" && k.Spec.Path != "" {
				ks = append(ks, k)
			}
		}
	}
	return ks
}

func TestTenantPathsExist(t *testing.T) {
	for _, c := range clusters {
		for _, k := range render(t, c) {
			p := filepath.Join(root, k.Spec.Path, "kustomization.yaml")
			if _, err := os.Stat(p); err != nil {
				t.Errorf("%s: %s: path %s has no kustomization.yaml", c, k.Metadata.Name, k.Spec.Path)
			}
		}
	}
}

func TestDependsOnExists(t *testing.T) {
	for _, c := range clusters {
		all := append(render(t, c), clusterKustomizations(t, c)...)
		names := map[string]bool{}
		for _, k := range all {
			if names[k.Metadata.Name] {
				t.Errorf("%s: Kustomization %s defined twice", c, k.Metadata.Name)
			}
			names[k.Metadata.Name] = true
		}
		for _, k := range all {
			for _, d := range k.Spec.DependsOn {
				if !names[d.Name] {
					t.Errorf("%s: %s depends on %s, which does not exist", c, k.Metadata.Name, d.Name)
				}
			}
		}
	}
}

func TestClusterFolderPathsExist(t *testing.T) {
	for _, c := range clusters {
		for _, k := range clusterKustomizations(t, c) {
			if k.Spec.SourceRef.Name != "flux-system" {
				continue // another repository, checked where it lives
			}
			p := filepath.Join(root, k.Spec.Path)
			if _, err := os.Stat(p); err != nil {
				t.Errorf("%s: %s: path %s does not exist", c, k.Metadata.Name, k.Spec.Path)
			}
		}
	}
}

func TestFluxInstanceSyncsItsOwnClusterFolder(t *testing.T) {
	for _, c := range clusters {
		var fi struct {
			Spec struct {
				Sync struct {
					URL  string `json:"url"`
					Ref  string `json:"ref"`
					Path string `json:"path"`
				} `json:"sync"`
			} `json:"spec"`
		}
		readYAML(t, "gitops/fleet/clusters/"+c+"/flux-system/flux-instance.yaml", &fi)
		if fi.Spec.Sync.Path != "gitops/fleet/clusters/"+c {
			t.Errorf("%s: FluxInstance syncs %q", c, fi.Spec.Sync.Path)
		}
		if !strings.HasSuffix(fi.Spec.Sync.URL, "/TEKNOLOGI-KONSTRUKT.git") {
			t.Errorf("%s: FluxInstance syncs %q", c, fi.Spec.Sync.URL)
		}
	}
}
