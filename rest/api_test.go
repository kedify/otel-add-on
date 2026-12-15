package rest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pcommon"

	"github.com/kedify/otel-add-on/metric"
	"github.com/kedify/otel-add-on/types"
	"github.com/kedify/otel-add-on/util"
)

func TestPodReadinessAfterCollectorHook(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "collector")
	store := metric.NewMetricStore(&util.Config{HAEnabled: true, MetricStoreRetentionSeconds: 60})
	a := api{ms: store, readinessMarker: marker}
	status := func(handler gin.HandlerFunc) int {
		response := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(response)
		handler(ctx)
		return response.Code
	}
	if status(a.getPodReadiness) != http.StatusOK || status(a.getReadiness) != http.StatusServiceUnavailable {
		t.Fatal("the Pod should be ready during bootstrap while metric readiness stays unavailable")
	}
	if err := os.WriteFile(marker, []byte("true"), 0600); err != nil {
		t.Fatal(err)
	}
	if status(a.getPodReadiness) != http.StatusServiceUnavailable {
		t.Fatal("the Pod should require warm metric history once the Collector hook succeeds")
	}
	replacement := api{ms: store, readinessMarker: marker}
	if status(replacement.getPodReadiness) != http.StatusServiceUnavailable {
		t.Fatal("replacement Pods should require warm metric history from startup")
	}
}

func TestStoredMetricLabels(t *testing.T) {
	const name = "traefik_service_requests_total"
	store := metric.NewMetricStore(&util.Config{MetricStoreRetentionSeconds: 60})
	put := func(metricName types.MetricName, labels types.Labels) {
		store.Put(types.NewMetricEntry{
			Name: metricName, Labels: labels, MeasurementTime: pcommon.Timestamp(time.Now().Unix()),
		})
	}
	put(name, types.Labels{"code": 200, "method": "GET", "protocol": "http", "service": "podinfo"})
	put(name, types.Labels{"code": 200, "method": "POST", "protocol": "http", "service": "podinfo", "something": ""})
	put(name, types.Labels{"code": 302, "method": "GET", "protocol": "http", "service": "myapp", "foobar": "newOne"})
	put("other_metric", types.Labels{"method": "DELETE", "unrelated": "value"})

	a := api{ms: store}
	for _, tt := range []struct {
		handler gin.HandlerFunc
		path    string
		status  int
		want    string
	}{
		{a.getLabelNames, "names?metric=" + name, 200, `["code","foobar","method","protocol","service","something"]`},
		{a.getLabelValues, "values?metric=" + name + "&label=method", 200, `["GET","POST"]`},
		{a.getLabelValues, "values?metric=" + name + "&label=foobar", 200, `["newOne"]`},
		{a.getLabelValues, "values?metric=" + name + "&label=something", 200, `[""]`},
		{a.getLabelValues, "values?metric=" + name + "&label=code", 200, `["200","302"]`},
		{a.getLabelValues, "values?metric=" + name + "&label=unrelated", 200, `[]`},
		{a.getLabelNames, "names?metric=unknown", 200, `[]`},
		{a.getLabelNames, "names", 400, `{"error":"metric is required"}`},
		{a.getLabelValues, "values?label=method", 400, `{"error":"metric is required"}`},
		{a.getLabelValues, "values?metric=" + name, 400, `{"error":"label is required"}`},
	} {
		t.Run(tt.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(response)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/memstore/labels/"+tt.path, nil)
			tt.handler(ctx)
			require.Equal(t, tt.status, response.Code)
			require.JSONEq(t, tt.want, response.Body.String())
		})
	}
}

func TestQueryOperationsOverTime(t *testing.T) {
	store := metric.NewMetricStore(&util.Config{MetricStoreRetentionSeconds: 60})
	now := time.Now().Unix()
	for pod, values := range map[string][]float64{"a": {10, 12, 4}, "b": {20, 22, 32}, "c": {10, 10, 10}} {
		for i, value := range values {
			store.Put(types.NewMetricEntry{
				Name: "requests", Labels: types.Labels{"pod": pod}, MeasurementValue: value,
				MeasurementTime: pcommon.Timestamp(now - 4 + int64(i)*2),
			})
		}
	}
	// Pod a resets during the last interval. Handle that reset before summing pods.
	// The value 10 contributes once for pod a and once for pod c.
	for op, want := range map[string]float64{"rate": 4.5, "irate": 7, "increase": 18, "count": 9, "count_distinct": 7} {
		t.Run(op, func(t *testing.T) {
			body, err := json.Marshal(QueryRequest{Query: "sum(requests)", OperationOverTime: op})
			require.NoError(t, err)
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/memstore/query", bytes.NewReader(body))
			api{ms: store}.query(ctx)
			require.Equal(t, http.StatusOK, recorder.Code)
			var result OperationResult
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &result))
			require.True(t, result.Ok)
			require.Equal(t, want, result.Value)
		})
	}
}

func TestQueryLabelMatchers(t *testing.T) {
	store := metric.NewMetricStore(&util.Config{MetricStoreRetentionSeconds: 60})
	for _, series := range []struct {
		labels types.Labels
		value  float64
	}{
		{types.Labels{"queue": "orders-us", "environment": "prod"}, 10},
		{types.Labels{"queue": "orders-eu", "environment": "staging"}, 20},
		{types.Labels{"queue": "orders-unknown"}, 5},
		{types.Labels{"queue": "orders-dev", "environment": "dev"}, 100},
		{types.Labels{"queue": "payments", "environment": "prod"}, 100},
	} {
		store.Put(types.NewMetricEntry{
			Name: "queue_depth", Labels: series.labels, MeasurementValue: series.value,
			MeasurementTime: pcommon.Timestamp(time.Now().Unix()),
		})
	}
	for _, tt := range []struct {
		query  string
		status int
		value  float64
		error  bool
	}{
		{`queue_depth{queue=~"orders-.*",environment!="dev"}`, http.StatusOK, 35, false},
		{`count(queue_depth{queue=~"orders-.*",queue!~".*-dev"})`, http.StatusOK, 3, false},
		{`queue_depth{queue=orders-us}`, http.StatusOK, 10, false},
		{"max(\nclamp_min(queue_depth / 2, 1)\n)", http.StatusOK, 50, false},
		{`ln(queue_depth{queue="orders-us"} / 10)`, http.StatusOK, 0, false},
		{"1 + 2 * 3", http.StatusOK, 7, false},
		{`scalar(sum(queue_depth{queue=~"orders-us|orders-eu"})) - queue_depth{queue="orders-us"}`, http.StatusOK, 20, false},
		{`sum(queue_depth{queue="orders-us"}) - (sum(queue_depth{queue="not-created"}) or vector(0))`, http.StatusOK, 10, false},
		{`sum(queue_depth{queue="orders-us"}) - (sum(queue_depth{queue="orders-eu"}) or vector(0))`, http.StatusOK, -10, false},
		{"missing or vector(0)", http.StatusOK, 0, false},
		{"vector(queue_depth)", http.StatusBadRequest, 0, true},
		{"queue_depth or 0", http.StatusBadRequest, 0, true},
		{"scalar(queue_depth)", http.StatusBadRequest, 0, true},
		{"scalar(missing)", http.StatusBadRequest, 0, true},
		{"scalar(1)", http.StatusBadRequest, 0, true},
		{"1 / 0", http.StatusBadRequest, 0, true},
		{`ln(-queue_depth)`, http.StatusBadRequest, 0, true},
		{"missing + 10", http.StatusOK, -1, true},
		{"sum(1)", http.StatusBadRequest, 0, true},
		{`queue_depth{queue="missing"}`, http.StatusOK, -1, true},
		{`queue_depth{queue=~"["}`, http.StatusBadRequest, 0, true},
		{`queue_depth{queue=="orders"}`, http.StatusBadRequest, 0, true},
	} {
		t.Run(tt.query, func(t *testing.T) {
			body, err := json.Marshal(QueryRequest{Query: tt.query, OperationOverTime: "last_one"})
			if err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/memstore/query", bytes.NewReader(body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			api{ms: store}.query(ctx)
			if recorder.Code != tt.status {
				t.Fatalf("got status %d, want %d: %s", recorder.Code, tt.status, recorder.Body)
			}
			var result OperationResult
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Value != tt.value || (result.Error != "") != tt.error {
				t.Errorf("unexpected response: %+v", result)
			}
			if tt.status == http.StatusOK && !result.Ok {
				t.Errorf("expected successful response: %+v", result)
			}
		})
	}
}
