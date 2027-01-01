// Package metrics 进程内轻量指标：HTTP 请求计数/耗时、队列入队/处理计数，按 Prometheus 文本格式暴露。
// 不引入第三方依赖，MOCK_MODE 与单机桌面端同样可用。
package metrics

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type httpKey struct {
	method string
	route  string
	status string
}

type httpStat struct {
	count atomic.Int64
	sumNs atomic.Int64
}

type procKey struct {
	name   string
	result string
}

// Registry 指标注册表；Default() 返回进程级单例（中间件、队列、/metrics 共用）。
type Registry struct {
	start time.Time
	mu    sync.Mutex
	http  map[httpKey]*httpStat
	enq   map[string]*atomic.Int64
	proc  map[procKey]*atomic.Int64
}

// NewRegistry 创建独立注册表（测试用）。
func NewRegistry() *Registry {
	return &Registry{
		start: time.Now(),
		http:  map[httpKey]*httpStat{},
		enq:   map[string]*atomic.Int64{},
		proc:  map[procKey]*atomic.Int64{},
	}
}

var defaultRegistry = NewRegistry()

// Default 返回进程级默认注册表。
func Default() *Registry { return defaultRegistry }

// ObserveHTTP 记录一次 HTTP 请求（路由、方法、状态码与耗时）。
func (r *Registry) ObserveHTTP(method, route string, status int, d time.Duration) {
	if route == "" {
		route = "unmatched"
	}
	k := httpKey{method: method, route: route, status: fmt.Sprintf("%d", status)}
	r.mu.Lock()
	st, ok := r.http[k]
	if !ok {
		st = &httpStat{}
		r.http[k] = st
	}
	r.mu.Unlock()
	st.count.Add(1)
	if d > 0 {
		st.sumNs.Add(int64(d))
	}
}

// RecordEnqueue 记录一次任务入队。
func (r *Registry) RecordEnqueue(taskType string) {
	r.mu.Lock()
	c, ok := r.enq[taskType]
	if !ok {
		c = &atomic.Int64{}
		r.enq[taskType] = c
	}
	r.mu.Unlock()
	c.Add(1)
}

// RecordProcessed 记录一次任务处理结果（ok=true 成功，false 失败）。
func (r *Registry) RecordProcessed(taskType string, ok bool) {
	result := "failed"
	if ok {
		result = "ok"
	}
	k := procKey{name: taskType, result: result}
	r.mu.Lock()
	c, exists := r.proc[k]
	if !exists {
		c = &atomic.Int64{}
		r.proc[k] = c
	}
	r.mu.Unlock()
	c.Add(1)
}

// Gauge 当前值型指标（由调用方实时采集，如队列深度）。
type Gauge struct {
	Name   string
	Help   string
	Labels map[string]string
	Value  float64
}

func escapeLabel(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	return v
}

func formatLabels(labels map[string]string) string {
	if len(labels) == 0 {
		return ""
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf(`%s="%s"`, k, escapeLabel(labels[k])))
	}
	return "{" + strings.Join(parts, ",") + "}"
}

func formatFloat(v float64) string {
	if v == float64(int64(v)) {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%g", v)
}

// Render 输出 Prometheus 文本格式（version 0.0.4）；extra 为本次采集的实时 Gauge。
func (r *Registry) Render(extra []Gauge) string {
	var b strings.Builder
	r.mu.Lock()
	httpKeys := make([]httpKey, 0, len(r.http))
	for k := range r.http {
		httpKeys = append(httpKeys, k)
	}
	sort.Slice(httpKeys, func(i, j int) bool {
		if httpKeys[i].route != httpKeys[j].route {
			return httpKeys[i].route < httpKeys[j].route
		}
		if httpKeys[i].method != httpKeys[j].method {
			return httpKeys[i].method < httpKeys[j].method
		}
		return httpKeys[i].status < httpKeys[j].status
	})
	type httpRow struct {
		key   httpKey
		count int64
		sumNs int64
	}
	httpRows := make([]httpRow, 0, len(httpKeys))
	for _, k := range httpKeys {
		st := r.http[k]
		httpRows = append(httpRows, httpRow{k, st.count.Load(), st.sumNs.Load()})
	}
	enqTypes := make([]string, 0, len(r.enq))
	for t := range r.enq {
		enqTypes = append(enqTypes, t)
	}
	sort.Strings(enqTypes)
	type enqRow struct {
		name string
		val  int64
	}
	enqRows := make([]enqRow, 0, len(enqTypes))
	for _, t := range enqTypes {
		enqRows = append(enqRows, enqRow{t, r.enq[t].Load()})
	}
	procKeys := make([]procKey, 0, len(r.proc))
	for k := range r.proc {
		procKeys = append(procKeys, k)
	}
	sort.Slice(procKeys, func(i, j int) bool {
		if procKeys[i].name != procKeys[j].name {
			return procKeys[i].name < procKeys[j].name
		}
		return procKeys[i].result < procKeys[j].result
	})
	type procRow struct {
		key procKey
		val int64
	}
	procRows := make([]procRow, 0, len(procKeys))
	for _, k := range procKeys {
		procRows = append(procRows, procRow{k, r.proc[k].Load()})
	}
	r.mu.Unlock()

	// HTTP 请求计数
	b.WriteString("# HELP weaveclip_http_requests_total Total HTTP requests handled.\n")
	b.WriteString("# TYPE weaveclip_http_requests_total counter\n")
	for _, row := range httpRows {
		labels := map[string]string{"method": row.key.method, "route": row.key.route, "status": row.key.status}
		fmt.Fprintf(&b, "weaveclip_http_requests_total%s %d\n", formatLabels(labels), row.count)
	}
	// HTTP 耗时
	b.WriteString("# HELP weaveclip_http_request_duration_seconds_sum Total time spent serving HTTP requests.\n")
	b.WriteString("# TYPE weaveclip_http_request_duration_seconds_sum counter\n")
	for _, row := range httpRows {
		labels := map[string]string{"method": row.key.method, "route": row.key.route}
		fmt.Fprintf(&b, "weaveclip_http_request_duration_seconds_sum%s %s\n", formatLabels(labels), formatFloat(float64(row.sumNs)/1e9))
	}
	b.WriteString("# HELP weaveclip_http_request_duration_seconds_count Total number of HTTP requests timed.\n")
	b.WriteString("# TYPE weaveclip_http_request_duration_seconds_count counter\n")
	for _, row := range httpRows {
		labels := map[string]string{"method": row.key.method, "route": row.key.route}
		fmt.Fprintf(&b, "weaveclip_http_request_duration_seconds_count%s %d\n", formatLabels(labels), row.count)
	}
	// 队列入队/处理
	b.WriteString("# HELP weaveclip_queue_enqueued_total Tasks enqueued by type.\n")
	b.WriteString("# TYPE weaveclip_queue_enqueued_total counter\n")
	for _, row := range enqRows {
		fmt.Fprintf(&b, "weaveclip_queue_enqueued_total%s %d\n", formatLabels(map[string]string{"type": row.name}), row.val)
	}
	b.WriteString("# HELP weaveclip_queue_processed_total Tasks processed by type and result.\n")
	b.WriteString("# TYPE weaveclip_queue_processed_total counter\n")
	for _, row := range procRows {
		fmt.Fprintf(&b, "weaveclip_queue_processed_total%s %d\n", formatLabels(map[string]string{"type": row.key.name, "result": row.key.result}), row.val)
	}
	// 运行时
	b.WriteString("# HELP weaveclip_process_uptime_seconds Process uptime in seconds.\n")
	b.WriteString("# TYPE weaveclip_process_uptime_seconds gauge\n")
	fmt.Fprintf(&b, "weaveclip_process_uptime_seconds %s\n", formatFloat(time.Since(r.start).Seconds()))
	b.WriteString("# HELP weaveclip_goroutines Current number of goroutines.\n")
	b.WriteString("# TYPE weaveclip_goroutines gauge\n")
	fmt.Fprintf(&b, "weaveclip_goroutines %d\n", runtime.NumGoroutine())

	// 调用方实时采集的 Gauge（按名称分组，保持 HELP/TYPE 只输出一次）
	if len(extra) > 0 {
		byName := map[string][]Gauge{}
		names := make([]string, 0)
		for _, g := range extra {
			if _, ok := byName[g.Name]; !ok {
				names = append(names, g.Name)
			}
			byName[g.Name] = append(byName[g.Name], g)
		}
		sort.Strings(names)
		for _, name := range names {
			list := byName[name]
			help := list[0].Help
			if help != "" {
				fmt.Fprintf(&b, "# HELP %s %s\n", name, help)
			}
			fmt.Fprintf(&b, "# TYPE %s gauge\n", name)
			for _, g := range list {
				fmt.Fprintf(&b, "%s%s %s\n", name, formatLabels(g.Labels), formatFloat(g.Value))
			}
		}
	}
	return b.String()
}
