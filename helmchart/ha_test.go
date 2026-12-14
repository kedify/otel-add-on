package helmchart_test

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/util/yaml"
)

func TestHAChart(t *testing.T) {
	helm, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("Helm is required for chart rendering tests")
	}
	archives, err := filepath.Glob("otel-add-on/charts/opentelemetry-collector-*.tgz")
	if err != nil {
		t.Fatal(err)
	}
	if len(archives) == 0 {
		t.Skip("run helm dependency build helmchart/otel-add-on before chart rendering tests")
	}
	render := func(t *testing.T, values string, extra ...string) ([]map[string]any, []byte) {
		t.Helper()
		file := filepath.Join(t.TempDir(), "values.yaml")
		if err := os.WriteFile(file, []byte(values), 0600); err != nil {
			t.Fatal(err)
		}
		args := append([]string{"template", "scaling", "otel-add-on", "--namespace", "keda", "-f", file}, extra...)
		// Helm can warn on stderr when a values file clears a default with null.
		cmd := exec.Command(helm, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		output, err := cmd.Output()
		if err != nil {
			t.Fatalf("helm template: %v\n%s", err, stderr.String())
		}
		decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(output), 4096)
		var objects []map[string]any
		for {
			var object map[string]any
			if err := decoder.Decode(&object); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
			if object != nil {
				objects = append(objects, object)
			}
		}
		return objects, output
	}
	field := func(object map[string]any, keys ...string) any {
		var result any = object
		for _, key := range keys {
			result = result.(map[string]any)[key]
		}
		return result
	}
	t.Run("disabled", func(t *testing.T) {
		objects, original := render(t, "replicaCount: 2\n")
		_, explicit := render(t, "replicaCount: 2\nsettings:\n  ha:\n    enabled: false\n    replicas: 5\n")
		if !bytes.Equal(original, explicit) {
			t.Fatal("disabled HA settings changed the render")
		}
		for _, object := range objects {
			if object["kind"] == "StatefulSet" {
				t.Fatal("disabled HA rendered a StatefulSet")
			}
			if object["kind"] == "Deployment" && field(object, "spec", "replicas") != float64(2) {
				t.Fatal("legacy replicaCount changed")
			}
			if object["kind"] == "Service" && len(field(object, "spec", "ports").([]any)) != 4 {
				t.Fatal("legacy Service ports changed")
			}
		}
	})
	for _, tc := range []struct {
		name             string
		collectorEnabled bool
		want             string
	}{
		{"operator only", false, "/readyz"},
		{"operator with collector", true, "/pod-readyz"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			objects, _ := render(t, "settings:\n  ha:\n    enabled: true\n",
				"--show-only", "templates/deployment.yaml",
				"--set", "otelOperator.enabled=true",
				"--set", fmt.Sprintf("otelOperatorCrs[0].enabled=%t", tc.collectorEnabled))
			container := field(objects[0], "spec", "template", "spec", "containers").([]any)[0].(map[string]any)
			if path := field(container, "readinessProbe", "httpGet", "path"); path != tc.want {
				t.Errorf("readiness probe path = %v, want %s", path, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		name, exporter, want, override string
	}{
		{"otlp", "otlp", "otlp_grpc", ""},
		{"otlp without rewrite", "otlp", "otlp", "rewriteDeprecatedComponentNames=false"},
		{"otlp_grpc", "otlp_grpc", "otlp_grpc", ""},
		{"otlp_grpc without rewrite", "otlp_grpc", "otlp_grpc", "rewriteDeprecatedComponentNames=false"},
		{"otlp_grpc without default", "otlp_grpc", "otlp_grpc", "alternateConfig.exporters.otlp=null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := fmt.Sprintf(`settings:
  ha:
    enabled: true
    replicas: 2
otelCollector:
  enabled: true
  alternateConfig:
    exporters:
      %s:
        endpoint: https://ingest.{{ .Release.Namespace }}.svc:4317
    service:
      pipelines:
        metrics:
          exporters: [debug, %s]
`, tc.exporter, tc.exporter)
			args := []string{"--show-only", "charts/otelCollector/templates/configmap.yaml"}
			if tc.override != "" {
				args = append(args, "--set", "otelCollector."+tc.override)
			}
			objects, _ := render(t, values, args...)
			var config map[string]any
			if err := yaml.Unmarshal([]byte(field(objects[0], "data", "relay").(string)), &config); err != nil {
				t.Fatal(err)
			}
			want := []any{"debug", tc.want + "/scaler-0", tc.want + "/scaler-1"}
			if got := field(config, "service", "pipelines", "metrics", "exporters").([]any); !slices.Equal(got, want) {
				t.Fatalf("metrics exporters = %v, want %v", got, want)
			}
			for i, id := range want[1:] {
				exporter := field(config, "exporters", id.(string)).(map[string]any)
				if exporter["endpoint"] != fmt.Sprintf("scaling-%d.scaling-h.keda.svc:4317", i) {
					t.Errorf("%s endpoint = %v", id, exporter["endpoint"])
				}
				if got := field(exporter, "tls", "server_name_override"); got != "ingest.keda.svc" {
					t.Errorf("%s TLS server name = %v, want ingest.keda.svc", id, got)
				}
			}
		})
	}
	for _, values := range []string{
		"settings:\n  ha:\n    enabled: true\n    replicas: 3\n",
		"settings:\n  ha:\n    enabled: true\n    replicas: 3\nnamespace: telemetry\nfullnameOverride: scaler\nservice:\n  name: ingestion\n",
	} {
		t.Run(strings.ReplaceAll(values, "\n", "/"), func(t *testing.T) {
			values += "otelCollector:\n  enabled: true\notelOperatorCrs:\n  - enabled: true\n    name: managed\n"
			objects, _ := render(t, values)
			var scaler map[string]any
			for _, object := range objects {
				if object["kind"] == "StatefulSet" {
					scaler = object
					break
				}
			}
			if scaler == nil {
				t.Fatal("HA must create a StatefulSet")
			}
			governing := field(scaler, "spec", "serviceName").(string)
			expectedEndpoints := map[string]bool{}
			for ordinal := range 3 {
				expectedEndpoints[fmt.Sprintf("%s-%d.%s.%s.svc:4317", field(scaler, "metadata", "name"), ordinal, governing, field(scaler, "metadata", "namespace"))] = true
			}
			services, statefulsets, configs := 0, 0, 0
			for _, object := range objects {
				switch object["kind"] {
				case "Deployment":
					if field(object, "metadata", "name") != "otelcol" {
						t.Fatal("HA rendered a scaler Deployment")
					}
				case "StatefulSet":
					statefulsets++
					if field(object, "spec", "replicas") != float64(3) {
						t.Fatal("incorrect HA replica count")
					}
					container := field(object, "spec", "template", "spec", "containers").([]any)[0].(map[string]any)
					if field(container, "readinessProbe", "httpGet", "path") != "/pod-readyz" || field(container, "livenessProbe", "httpGet", "path") != "/info" {
						t.Fatal("HA with a Collector hook must use /pod-readyz for readiness and /info for liveness")
					}
					haEnabled := false
					for _, item := range container["env"].([]any) {
						env := item.(map[string]any)
						if env["name"] == "HA_ENABLED" && env["value"] == "true" {
							haEnabled = true
						}
					}
					if !haEnabled {
						t.Fatal("HA workload must enable runtime warmup")
					}
				case "Service":
					name := field(object, "metadata", "name").(string)
					if name == "otelcol" {
						continue
					}
					services++
					if strings.HasSuffix(name, "-h") {
						if name != governing {
							t.Fatal("StatefulSet must use the ingestion Service as its governing Service")
						}
						if field(object, "spec", "clusterIP") != "None" || field(object, "spec", "publishNotReadyAddresses") != true {
							t.Fatal("ingestion must bypass readiness")
						}
						if len(field(object, "spec", "ports").([]any)) != 1 {
							t.Fatal("ingestion Service must expose only OTLP")
						}
					} else if len(field(object, "spec", "ports").([]any)) != 3 {
						t.Fatal("query Service must expose the three other ports")
					} else if field(object, "spec", "publishNotReadyAddresses") == true {
						t.Fatal("query Service must respect Pod readiness")
					}
				case "ConfigMap":
					data, _ := object["data"].(map[string]any)
					var config map[string]any
					exporterPrefix := "otlp/"
					if relay, ok := data["relay"]; ok {
						// The Collector subchart rewrites otlp IDs and pipeline references by
						// default. Operator-managed Collectors bypass that rewrite.
						exporterPrefix = "otlp_grpc/"
						if err := yaml.Unmarshal([]byte(relay.(string)), &config); err != nil {
							t.Fatal(err)
						}
					} else if content, ok := data["content"]; ok {
						var cr map[string]any
						if err := yaml.Unmarshal([]byte(content.(string)), &cr); err != nil {
							t.Fatal(err)
						}
						config = field(cr, "spec", "config").(map[string]any)
					} else {
						continue
					}
					configs++
					var endpoints []string
					for name, raw := range config["exporters"].(map[string]any) {
						if name == "debug" {
							continue
						}
						if !strings.HasPrefix(name, exporterPrefix) {
							t.Fatalf("invalid exporter component ID: %s", name)
						}
						exporter := raw.(map[string]any)
						if !expectedEndpoints[exporter["endpoint"].(string)] {
							t.Fatalf("exporter does not address a StatefulSet replica: %v", exporter["endpoint"])
						}
						endpoints = append(endpoints, exporter["endpoint"].(string))
						if field(exporter, "sending_queue", "enabled") != true || field(exporter, "retry_on_failure", "enabled") != true {
							t.Fatal("replica delivery must have independent queues and retries")
						}
					}
					if len(endpoints) != 3 || endpoints[0] == endpoints[1] || endpoints[1] == endpoints[2] {
						t.Fatal("collector must target every replica separately")
					}
					if len(field(config, "service", "pipelines", "metrics", "exporters").([]any)) < 3 {
						t.Fatal("metrics pipeline did not enable fanout")
					}
				}
			}
			if services != 2 || statefulsets != 1 || configs != 2 {
				t.Fatalf("unexpected HA resources: services=%d StatefulSets=%d collector configs=%d", services, statefulsets, configs)
			}
		})
	}
}
