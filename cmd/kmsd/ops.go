package main

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/kenshaw/kmsd/server"
)

// counter is a count with labels, which kmsd writes in the Prometheus text
// format by hand (D4, D11). A label never holds a CMID or an address, so the
// count of series has a bound.
type counter struct {
	name, help string
	labels     []string
	mu         sync.Mutex
	values     map[string]uint64
}

func newCounter(name, help string, labels ...string) *counter {
	return &counter{name: name, help: help, labels: labels, values: make(map[string]uint64)}
}

// inc adds 1 to the series with the label values.
func (c *counter) inc(values ...string) {
	var b strings.Builder
	for i, l := range c.labels {
		if i > 0 {
			b.WriteByte(',')
		}
		v := ""
		if i < len(values) {
			v = values[i]
		}
		fmt.Fprintf(&b, "%s=\"%s\"", l, escapeLabel(v))
	}
	c.mu.Lock()
	c.values[b.String()]++
	c.mu.Unlock()
}

func (c *counter) write(w io.Writer) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n", c.name, c.help, c.name)
	c.mu.Lock()
	keys := make([]string, 0, len(c.values))
	for k := range c.values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "%s{%s} %d\n", c.name, k, c.values[k])
	}
	c.mu.Unlock()
}

// escapeLabel escapes a label value as the text format needs.
func escapeLabel(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s)
}

// metrics are the counters of D11.
type metrics struct {
	requests  *counter
	responses *counter
	binds     *counter
	server    *server.Metrics
}

func newMetrics() *metrics {
	return &metrics{
		requests:  newCounter("kmsd_requests_total", "KMS requests by protocol version, product and result.", "version", "product", "result"),
		responses: newCounter("kmsd_responses_total", "RPC responses by the status that ends them.", "status"),
		binds:     newCounter("kmsd_binds_total", "Presentation contexts that a bind accepted, by transfer syntax.", "syntax"),
		server:    &server.Metrics{},
	}
}

func (m *metrics) write(w io.Writer) {
	m.requests.write(w)
	m.responses.write(w)
	m.binds.write(w)
	s := m.server
	fmt.Fprintf(w, "# HELP kmsd_connections_open Open connections.\n# TYPE kmsd_connections_open gauge\nkmsd_connections_open %d\n", s.Open.Load())
	fmt.Fprintf(w, "# HELP kmsd_connections_total Connections accepted.\n# TYPE kmsd_connections_total counter\nkmsd_connections_total %d\n", s.Accepted.Load())
	fmt.Fprintf(w, "# HELP kmsd_refused_total Connections closed at once by a limit.\n# TYPE kmsd_refused_total counter\n")
	fmt.Fprintf(w, "kmsd_refused_total{limit=\"per_ip\"} %d\nkmsd_refused_total{limit=\"public\"} %d\n", s.RefusedPerIP.Load(), s.RefusedPublic.Load())
	fmt.Fprintf(w, "# HELP kmsd_closed_total Connections that the server closed early.\n# TYPE kmsd_closed_total counter\n")
	fmt.Fprintf(w, "kmsd_closed_total{reason=\"protocol\"} %d\nkmsd_closed_total{reason=\"timeout\"} %d\n", s.ClosedByLimit.Load(), s.TimedOut.Load())
}

// opsHandler serves the operations port: /healthz, /readyz and /metrics.
func opsHandler(ready func() bool, m *metrics) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !ready() {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		m.write(w)
	})
	return mux
}
