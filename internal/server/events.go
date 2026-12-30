package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"promo-radar/internal/model"
)

// Coalesce slow clients' notifications without ever blocking a writer. Separate
// signals keep a scan update from displacing the last data invalidation.
type subscriber struct {
	scan    chan struct{}
	changed chan struct{}
}
type eventHub struct {
	mu      sync.Mutex
	clients map[*subscriber]bool
}

func (h *eventHub) signal(scan bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		target := c.changed
		if scan {
			target = c.scan
		}
		select {
		case target <- struct{}{}:
		default:
		}
	}
}
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodHead {
		w.WriteHeader(200)
		return
	}
	c := &subscriber{make(chan struct{}, 1), make(chan struct{}, 1)}
	h := &s.events
	h.mu.Lock()
	if h.clients == nil {
		h.clients = map[*subscriber]bool{}
	}
	h.clients[c] = true
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.clients, c); h.mu.Unlock() }()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	// Roll open dashboards over at the server's local midnight, even with scanning paused.
	nextDay := func() time.Duration {
		now := time.Now()
		return time.Until(time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()))
	}
	rollover := time.NewTimer(nextDay())
	defer rollover.Stop()
	pulse := time.NewTicker(20 * time.Second)
	defer pulse.Stop()
	scanFrame := func() string {
		s.infoMu.RLock()
		info := s.lastInfo
		s.infoMu.RUnlock()
		payload, _ := json.Marshal(info)
		return "event: scan\ndata: " + string(payload) + "\n\n"
	}
	// Subscribe first so no change is lost, then flush the snapshot before
	// selecting from the two independent notification queues.
	message := scanFrame()
	for {
		_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := fmt.Fprint(w, message); err != nil || rc.Flush() != nil {
			return
		}
		_ = rc.SetWriteDeadline(time.Time{})
		select {
		case <-r.Context().Done():
			return
		case <-c.scan:
			message = scanFrame()
		case <-c.changed:
			message = "event: changed\ndata: {\"kind\":\"dashboard\"}\n\n"
		case <-rollover.C:
			rollover.Reset(nextDay())
			message = "event: changed\ndata: {\"kind\":\"day\"}\n\n"
		case <-pulse.C:
			message = ": keepalive\n\n"
		}
	}
}

func (s *Server) readOnly(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return s.LANReadOnly && !net.ParseIP(host).IsLoopback()
}

type responseStatus struct {
	http.ResponseWriter
	status int
}

func (w *responseStatus) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	path := r.URL.Path
	api := strings.HasPrefix(path, "/api/")
	if api {
		w.Header().Set("Cache-Control", "no-store")
	}
	write := r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS"
	if write && s.readOnly(r) {
		writeError(w, 403, "局域网只读模式，修改请在本机进行")
		return
	}
	if api {
		if _, pattern := s.mux.Handler(r); pattern == "" {
			for _, method := range []string{"GET", "PUT", "POST", "DELETE"} {
				probe := r.Clone(r.Context())
				probe.Method = method
				if _, p := s.mux.Handler(probe); p != "" {
					w.Header().Set("Allow", method)
					writeError(w, 405, "请求方法不支持")
					return
				}
			}
			writeError(w, 404, "接口不存在")
			return
		}
	}
	if !write || !api {
		s.mux.ServeHTTP(w, r)
		return
	}
	const maxBody = 2 << 20
	if r.ContentLength > maxBody {
		writeError(w, 413, "请求内容过大")
		return
	}
	// Validate even chunked requests before acquiring mutation locks.
	data, e := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if e != nil {
		var limit *http.MaxBytesError
		if errors.As(e, &limit) {
			writeError(w, 413, "请求内容过大")
		} else {
			writeError(w, 400, "无法读取请求")
		}
		return
	}
	if len(bytes.TrimSpace(data)) > 0 && !json.Valid(data) {
		writeError(w, 400, "无效的 JSON 请求")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	if strings.HasPrefix(path, "/api/scan/") || strings.HasSuffix(path, "/enrich") || path == "/api/items/enrich-missing" {
		s.mux.ServeHTTP(w, r)
		return
	}
	// Hold a lock across the complete read-modify-write, not merely the two file calls.
	// Remote scanning and enrichment acquire this lock only when committing.
	lock := &s.writeMu
	if strings.HasPrefix(path, "/api/claims") {
		lock = &s.claimMu
	}
	lock.Lock()
	defer lock.Unlock()
	out := &responseStatus{ResponseWriter: w}
	s.mux.ServeHTTP(out, r)
	if out.status >= 200 && out.status < 300 {
		s.events.signal(false)
		if path == "/api/schedule" || path == "/api/profile" {
			s.events.signal(true)
		}
	}
}

func (s *Server) handleRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Read *bool `json:"read"`
	}
	if _, e := decodeOptionalJSON(r, &req); e != nil || req.Read == nil {
		writeError(w, 400, "请指定已读状态")
		return
	}
	items, err := s.Store.LoadItems()
	if err != nil {
		writeError(w, 500, "")
		return
	}
	for i := range items {
		it := &items[i]
		if it.ID != r.PathValue("item_id") {
			continue
		}
		if it.Read != *req.Read {
			it.Read = *req.Read
			if _, err = s.Store.SaveItems(items, 0); err != nil {
				writeError(w, 500, "")
				return
			}
		}
		writeJSON(w, 200, map[string]any{"id": it.ID, "read": it.Read})
		return
	}
	writeError(w, 404, "未找到该线报")
}

func validClaim(c model.ClaimRecord) bool {
	if c.RecordDate != "" {
		if _, e := time.Parse(time.DateOnly, c.RecordDate); e != nil {
			return false
		}
	}
	return strings.TrimSpace(c.Title) != "" && (c.Status == "sold" || c.Status == "pending" || c.Status == "expired") &&
		validMoney(c.CostYuan) && validMoney(c.ActualIncomeYuan) && validMoney(c.FaceValueYuan)
}
func validMoney(v float64) bool { return v >= 0 && v <= 1e9 }
func validBenefit(b model.RecurringBenefit) bool {
	if b.ReminderWeekday != nil && *b.ReminderWeekday != "" {
		switch strings.ToUpper(*b.ReminderWeekday) {
		case "MO", "TU", "WE", "TH", "FR", "SA", "SU":
		default:
			return false
		}
	}
	day := b.ReminderDayOfMonth
	return strings.TrimSpace(b.Title) != "" && (b.Cycle == "monthly" || b.Cycle == "weekly" || b.Cycle == "daily") &&
		(day == nil || *day >= 1 && *day <= 31) && validMoney(b.EstimatedValue)
}
