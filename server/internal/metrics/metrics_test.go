package metrics

import (
	"strings"
	"testing"
	"time"
)

func TestRegistry_RenderPrometheusText(t *testing.T) {
	r := NewRegistry()
	r.ObserveHTTP("GET", "/api/projects/:id", 200, 150*time.Millisecond)
	r.ObserveHTTP("GET", "/api/projects/:id", 200, 50*time.Millisecond)
	r.ObserveHTTP("POST", "", 404, 10*time.Millisecond)
	r.RecordEnqueue("render:render")
	r.RecordEnqueue("render:render")
	r.RecordProcessed("render:render", true)
	r.RecordProcessed("render:render", false)

	out := r.Render([]Gauge{
		{Name: "weaveclip_queue_pending", Help: "Tasks waiting in queue.", Labels: map[string]string{"type": "render:render"}, Value: 3},
	})
	for _, want := range []string{
		`# TYPE weaveclip_http_requests_total counter`,
		`weaveclip_http_requests_total{method="GET",route="/api/projects/:id",status="200"} 2`,
		`weaveclip_http_requests_total{method="POST",route="unmatched",status="404"} 1`,
		`weaveclip_http_request_duration_seconds_sum{method="GET",route="/api/projects/:id"} 0.2`,
		`weaveclip_http_request_duration_seconds_count{method="GET",route="/api/projects/:id"} 2`,
		`weaveclip_queue_enqueued_total{type="render:render"} 2`,
		`weaveclip_queue_processed_total{result="failed",type="render:render"} 1`,
		`weaveclip_queue_processed_total{result="ok",type="render:render"} 1`,
		`# TYPE weaveclip_process_uptime_seconds gauge`,
		`weaveclip_goroutines `,
		`# HELP weaveclip_queue_pending Tasks waiting in queue.`,
		`# TYPE weaveclip_queue_pending gauge`,
		`weaveclip_queue_pending{type="render:render"} 3`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("render output missing %q\n---\n%s", want, out)
		}
	}
}

func TestRegistry_LabelEscapingAndGaugeGrouping(t *testing.T) {
	r := NewRegistry()
	// 同名的多个 Gauge 只输出一次 HELP/TYPE
	out := r.Render([]Gauge{
		{Name: "weaveclip_queue_active", Help: "Active tasks.", Labels: map[string]string{"type": "analyze:project"}, Value: 1},
		{Name: "weaveclip_queue_active", Help: "Active tasks.", Labels: map[string]string{"type": "render:render"}, Value: 0},
		{Name: "weaveclip_custom_info", Help: "Escaped label.", Labels: map[string]string{"note": "a\"b\\c\nd"}, Value: 1},
	})
	if strings.Count(out, "# TYPE weaveclip_queue_active gauge") != 1 {
		t.Fatalf("gauge TYPE must be emitted once per metric name:\n%s", out)
	}
	if !strings.Contains(out, `weaveclip_queue_active{type="analyze:project"} 1`) ||
		!strings.Contains(out, `weaveclip_queue_active{type="render:render"} 0`) {
		t.Fatalf("gauge series missing:\n%s", out)
	}
	if !strings.Contains(out, `weaveclip_custom_info{note="a\"b\\c\nd"} 1`) {
		t.Fatalf("label escaping wrong:\n%s", out)
	}
	// 空注册表也应输出合法的运行时指标
	if s := NewRegistry().Render(nil); !strings.Contains(s, "weaveclip_goroutines") {
		t.Fatalf("empty render should still contain runtime metrics:\n%s", s)
	}
}
