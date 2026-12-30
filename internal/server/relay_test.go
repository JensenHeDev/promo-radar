package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"promo-radar/internal/crawler"
	"promo-radar/internal/model"
	"promo-radar/internal/storage"
)

type relaySource struct {
	name string
	scan func(context.Context, []model.PromoItem) crawler.ScanResult
}

func (s relaySource) Name() string { return s.name }

func (s relaySource) Scan(ctx context.Context, _ model.UserProfile, old []model.PromoItem) crawler.ScanResult {
	return s.scan(ctx, old)
}

func relayServer(t *testing.T, sources ...crawler.Source) *Server {
	t.Helper()
	s := New(storage.New(t.TempDir()), nil, nil)
	s.sources = sources
	s.NotifyFn = func(model.NotifyConfig, []model.PromoItem) int { return 0 }
	if _, err := s.Store.SaveProfile(model.UserProfile{}); err != nil {
		t.Fatal("cannot seed temporary profile")
	}
	return s
}

func relayRequest(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Read only while the handler is blocked. Several consecutive scan updates
// may coalesce, so validate each complete frame and return the latest snapshot.
func relayEvent[T any](t *testing.T, rec *httptest.ResponseRecorder, event string) T {
	t.Helper()
	synctest.Wait()
	frames, complete := strings.CutSuffix(rec.Body.String(), "\n\n")
	if !rec.Flushed || !complete {
		t.Fatalf("missing flushed %s event", event)
	}
	var latest T
	for frame := range strings.SplitSeq(frames, "\n\n") {
		payload, ok := strings.CutPrefix(frame, "event: "+event+"\ndata: ")
		var value T
		if !ok || json.Unmarshal([]byte(payload), &value) != nil {
			t.Fatalf("invalid %s event", event)
		}
		latest = value
	}
	rec.Body.Reset()
	rec.Flushed = false
	return latest
}

// Invoke the hook after registration, before the first event is written.
type relayOpeningStream struct {
	*httptest.ResponseRecorder
	onOpen func()
}

func (w *relayOpeningStream) Header() http.Header {
	if fn := w.onOpen; fn != nil {
		w.onOpen = nil
		fn()
	}
	return w.ResponseRecorder.Header()
}

func TestRelayFirstEventDuringChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := relayServer(t)
		for range 16 {
			ctx, cancel := context.WithCancel(t.Context())
			stream := &relayOpeningStream{httptest.NewRecorder(), func() { s.events.signal(false) }}
			go s.handleEvents(stream, httptest.NewRequestWithContext(ctx, "GET", "/api/events", nil))
			synctest.Wait()
			cancel()
			synctest.Wait()
			first, next, ok := strings.Cut(stream.Body.String(), "\n\n")
			if !stream.Flushed || !ok || !strings.HasPrefix(first, "event: scan\n") || !strings.HasPrefix(next, "event: changed\n") {
				t.Fatal("expected initial scan before the pending change")
			}
		}
	})
}

func TestRelayPublicSourceErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const marker = "private-mock-detail"
		s := relayServer(t, relaySource{"test-source", func(context.Context, []model.PromoItem) crawler.ScanResult {
			return crawler.ScanResult{Errors: []string{marker, marker + " HTTP 429", marker + " 无有效条目"}}
		}})
		h := s.Handler()
		scan := relayRequest(h, "POST", "/api/scan/all", "")
		dashboard := relayRequest(h, "GET", "/api/dashboard", "")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		stream := httptest.NewRecorder()
		go h.ServeHTTP(stream, httptest.NewRequestWithContext(ctx, "GET", "/api/events", nil))
		info := relayEvent[model.ScanInfo](t, stream, "scan")
		want := []string{"test-source 请求失败", "test-source HTTP 429", "test-source 无有效条目"}
		if !slices.Equal(info.Errors, want) {
			t.Error("unexpected public errors in the scan snapshot")
		}
		for _, rec := range []*httptest.ResponseRecorder{scan, dashboard} {
			if rec.Code != 200 || strings.Contains(rec.Body.String(), marker) || !strings.Contains(rec.Body.String(), want[0]) {
				t.Error("unexpected error detail in scan or dashboard")
			}
		}
	})
}

func TestRelayEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		first, second := make(chan struct{}), make(chan struct{})
		paused := func(name string, gate <-chan struct{}) relaySource {
			return relaySource{name, func(ctx context.Context, _ []model.PromoItem) crawler.ScanResult {
				select {
				case <-gate:
				case <-ctx.Done():
				}
				return crawler.ScanResult{FetchedThreads: 1}
			}}
		}
		s := relayServer(t, paused("first", first), paused("second", second))
		if _, err := s.Store.SaveItems([]model.PromoItem{{ID: "notice"}}, 0); err != nil {
			t.Fatal("cannot seed temporary item")
		}
		h := s.Handler()
		ctx, disconnect := context.WithCancel(t.Context())
		defer disconnect()
		stream := httptest.NewRecorder()
		exited := make(chan struct{})
		go func() {
			defer close(exited)
			h.ServeHTTP(stream, httptest.NewRequestWithContext(ctx, "GET", "/api/events", nil))
		}()
		initial := relayEvent[model.ScanInfo](t, stream, "scan")
		if stream.Code != 200 || stream.Header().Get("Content-Type") != "text/event-stream" ||
			initial.Running || initial.IntervalMinutes != s.lastInfo.IntervalMinutes || len(s.events.clients) != 1 {
			t.Fatal("invalid initial scan snapshot or subscription")
		}

		if rec := relayRequest(h, "PUT", "/api/items/missing/read", `{"read":true}`); rec.Code != 404 {
			t.Fatalf("missing item returned HTTP %d", rec.Code)
		}
		synctest.Wait()
		if stream.Body.Len() != 0 {
			t.Fatal("rejected mutation published an event")
		}
		if rec := relayRequest(h, "PUT", "/api/items/notice/read", `{"read":true}`); rec.Code != 200 {
			t.Fatalf("mark read returned HTTP %d", rec.Code)
		}
		change := relayEvent[map[string]string](t, stream, "changed")
		if change["kind"] != "dashboard" && change["kind"] != "items" {
			t.Fatal("change did not invalidate the item list")
		}

		scanCtx, stopScan := context.WithCancel(t.Context())
		defer stopScan()
		scan := httptest.NewRecorder()
		go h.ServeHTTP(scan, httptest.NewRequestWithContext(scanCtx, "POST", "/api/scan/all", nil))
		if start := relayEvent[model.ScanInfo](t, stream, "scan"); !start.Running || start.Stage == "" {
			t.Fatal("missing scan start")
		}
		close(first)
		if step := relayEvent[model.ScanInfo](t, stream, "scan"); !step.Running || !strings.Contains(step.Stage, "first") {
			t.Fatal("missing source progress")
		}
		close(second)
		end := relayEvent[model.ScanInfo](t, stream, "scan")
		if scan.Code != 200 || end.Running || end.LastScanAt == nil || end.FetchedThreads != 2 {
			t.Fatal("missing final scan snapshot")
		}

		disconnect()
		synctest.Wait()
		select {
		case <-exited:
		default:
			t.Fatal("event handler still running after disconnect")
		}
		if len(s.events.clients) != 0 {
			t.Fatal("subscriber retained after disconnect")
		}
	})
}

func TestRelayScanPartialSuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var sourceTimeout, lateReturn time.Time
		s := relayServer(t,
			relaySource{"fault", func(context.Context, []model.PromoItem) crawler.ScanResult {
				return crawler.ScanResult{Errors: []string{"fault 请求失败"}}
			}},
			relaySource{"broken", func(context.Context, []model.PromoItem) crawler.ScanResult {
				panic("mock panic detail")
			}},
			relaySource{"slow", func(ctx context.Context, _ []model.PromoItem) crawler.ScanResult {
				<-ctx.Done()
				if ctx.Err() == context.DeadlineExceeded {
					sourceTimeout = time.Now()
				}
				return crawler.ScanResult{Errors: []string{"slow 已超时"}}
			}},
			relaySource{"late", func(context.Context, []model.PromoItem) crawler.ScanResult {
				// Ignore cancellation and outlive even the whole scan's budget.
				time.Sleep(2 * time.Minute)
				lateReturn = time.Now()
				return crawler.ScanResult{NewItems: []model.PromoItem{{ID: "late", Title: "迟到结果"}}}
			}},
			relaySource{"healthy", func(context.Context, []model.PromoItem) crawler.ScanResult {
				return crawler.ScanResult{
					FetchedThreads: 3, DetailFetched: 1,
					NewItems: []model.PromoItem{{ID: "saved", Source: "healthy", Title: "模拟优惠"}},
				}
			}},
		)
		rec := relayRequest(s.Handler(), "POST", "/api/scan/all", "")
		finished := time.Now()
		saved, loadErr := storage.New(s.Store.BaseDir).LoadItems()
		// Let the late worker exit before asserting, even on a failing path.
		synctest.Sleep(2 * time.Minute)
		if sourceTimeout.IsZero() || !sourceTimeout.Before(finished) || !lateReturn.After(finished) {
			t.Fatal("individual source deadline and overall scan cutoff were not isolated")
		}
		if loadErr != nil || len(saved) != 1 || saved[0].ID != "saved" || saved[0].Source != "healthy" {
			t.Fatal("successful source was not on disk when scan returned")
		}
		var result struct {
			Fetched int      `json:"fetched_threads"`
			Details int      `json:"detail_fetched"`
			New     int      `json:"new_count"`
			Errors  []string `json:"errors"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil {
			t.Fatalf("partial scan failed, HTTP %d", rec.Code)
		}
		if result.Fetched != 3 || result.Details != 1 || result.New != 1 {
			t.Fatal("incorrect partial scan totals")
		}
		if len(result.Errors) != 4 || strings.Contains(rec.Body.String(), "mock panic detail") {
			t.Fatal("missing source failure or exposed panic detail")
		}
		for _, name := range []string{"fault", "broken", "slow", "late"} {
			if !slices.ContainsFunc(result.Errors, func(msg string) bool { return strings.Contains(msg, name) }) {
				t.Fatalf("no failure reported for %s", name)
			}
		}
		rows, err := storage.New(s.Store.BaseDir).LoadItems()
		if err != nil || len(rows) != 1 || rows[0].ID != "saved" {
			t.Fatal("late source changed the persisted result")
		}
	})
}

func TestRelayReadDuringScan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		resume := make(chan struct{})
		var sawUnread bool
		s := relayServer(t, relaySource{"paused", func(ctx context.Context, old []model.PromoItem) crawler.ScanResult {
			sawUnread = len(old) == 1 && old[0].ID == "original" && !old[0].Read
			select {
			case <-ctx.Done():
				return crawler.ScanResult{}
			case <-resume:
			}
			return crawler.ScanResult{NewItems: []model.PromoItem{
				{ID: "original", Title: "原有活动", Body: "新增详情"},
				{ID: "added", Title: "新活动"},
			}}
		}})
		if _, err := s.Store.SaveItems([]model.PromoItem{{ID: "original", Title: "原有活动"}}, 0); err != nil {
			t.Fatal("cannot seed unread item")
		}

		h := s.Handler()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		scan := httptest.NewRecorder()
		go h.ServeHTTP(scan, httptest.NewRequestWithContext(ctx, "POST", "/api/scan/all", nil))
		synctest.Wait()
		if !sawUnread {
			t.Fatal("scan did not take the unread snapshot")
		}
		read := relayRequest(h, "PUT", "/api/items/original/read", `{"read":true}`)
		var ack struct {
			ID   string
			Read bool
		}
		if read.Code != 200 || json.Unmarshal(read.Body.Bytes(), &ack) != nil || ack.ID != "original" || !ack.Read {
			t.Fatal("mark read was not acknowledged during scan")
		}
		close(resume)
		synctest.Wait()
		var result struct {
			New int `json:"new_count"`
		}
		if scan.Code != 200 || json.Unmarshal(scan.Body.Bytes(), &result) != nil || result.New != 1 {
			t.Fatal("scan did not distinguish added and enriched items")
		}
		rows, err := storage.New(s.Store.BaseDir).LoadItems()
		if err != nil || len(rows) != 2 {
			t.Fatal("merged items not persisted")
		}
		byID := map[string]model.PromoItem{rows[0].ID: rows[0], rows[1].ID: rows[1]}
		if !byID["original"].Read || byID["original"].Body != "新增详情" || byID["added"].Title != "新活动" {
			t.Fatal("merge lost the read flag, enrichment or new item")
		}
	})
}

func TestRelayConcurrentToggleClaim(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := relayServer(t)
		const history = "1998-05"
		period := CurrentPeriodKey("monthly")
		// Odd and even toggle counts exercise both same-row contention and
		// independent edits to other rows in the same file.
		counts := map[string]int{"odd": 5, "even": 4, "single": 1}
		var benefits []model.RecurringBenefit
		for id := range counts {
			benefits = append(benefits, model.RecurringBenefit{
				ID: id, Title: id, Cycle: "monthly", ClaimedPeriods: []string{history},
			})
		}
		if _, err := s.Store.SaveRecurring(benefits); err != nil {
			t.Fatal("cannot seed recurring benefits")
		}

		h := s.Handler()
		start := make(chan struct{})
		responses := make(map[string][]*httptest.ResponseRecorder)
		for id, n := range counts {
			replies := make([]*httptest.ResponseRecorder, n)
			responses[id] = replies
			for i := range replies {
				go func() {
					<-start
					replies[i] = relayRequest(h, "POST", "/api/recurring/"+id+"/toggle-claim", "")
				}()
			}
		}
		synctest.Wait()
		close(start)
		synctest.Wait()

		claimed := []string{history, period}
		for id, replies := range responses {
			positive := 0
			for _, rec := range replies {
				var result struct {
					Benefit model.RecurringBenefit
					Claimed *bool
					Period  string
				}
				if rec == nil || rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &result) != nil ||
					result.Benefit.ID != id || result.Period != period || result.Claimed == nil {
					t.Fatalf("invalid toggle response for %s", id)
				}
				want := []string{history}
				if *result.Claimed {
					positive++
					want = claimed
				}
				if !slices.Equal(result.Benefit.ClaimedPeriods, want) {
					t.Fatalf("inconsistent claim history for %s", id)
				}
			}
			if positive != (counts[id]+1)/2 {
				t.Fatalf("lost toggles for %s", id)
			}
		}
		rows, err := storage.New(s.Store.BaseDir).LoadRecurring()
		if err != nil || len(rows) != len(counts) {
			t.Fatal("benefits lost during concurrent toggles")
		}
		for _, row := range rows {
			want := []string{history}
			if counts[row.ID]%2 == 1 {
				want = claimed
			}
			if counts[row.ID] == 0 || !slices.Equal(row.ClaimedPeriods, want) {
				t.Fatal("persisted claim history does not match toggle parity")
			}
		}
	})
}
