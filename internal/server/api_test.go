package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"promo-radar/internal/model"
)

func TestAPIErrors(t *testing.T) {
	s, _ := newTestServer(t)
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/claims", `{"title":"模拟","record_date":"2025-02-29"}`, 400},
		{"POST", "/api/claims", `{"title":"模拟","cost_yuan":-1}`, 400},
		{"POST", "/api/claims", `{"title":"模拟","status":"other"}`, 400},
		{"GET", "/api/claims?month=2025-18", "", 400},
		{"POST", "/api/schedule", "{}", 400},
		{"POST", "/api/schedule", `{"interval_minutes":-1}`, 400},
		{"POST", "/api/recurring", `{"title":"模拟","cycle":"sometimes"}`, 400},
		{"POST", "/api/recurring", `{"title":"模拟","reminder_day_of_month":33}`, 400},
		{"POST", "/api/items/enrich-missing?limit=abc", "", 400},
		{"PUT", "/api/items/missing/read", "{}", 400},
		{"PUT", "/api/items/missing/read", `{"read":false}`, 404},
		{"GET", "/api/missing", "", 404},
		{"DELETE", "/api/dashboard", "", 405},
		{"POST", "/api/ingest", "{", 400},
		{"POST", "/api/ingest", strings.Repeat("a", 2<<20+1), 413},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.ContentLength = -1
		rr := httptest.NewRecorder()
		s.Handler().ServeHTTP(rr, req)
		var out struct{ Code, Detail string }
		if rr.Code != tc.want || json.Unmarshal(rr.Body.Bytes(), &out) != nil || out.Code == "" || out.Detail == "" {
			t.Errorf("%s %s got %d; want structured %d", tc.method, tc.path, rr.Code, tc.want)
		}
	}
}

func TestReadOnlyAndCrossOrigin(t *testing.T) {
	s, _ := newTestServer(t)
	s.LANReadOnly = true
	h := s.Handler()
	for _, tc := range []struct {
		addr, origin string
		want         int
	}{
		{"192.0.2.1:12345", "", 403}, {"[2001:db8::1]:12345", "", 403},
		{"127.0.0.1:5678", "https://other.example", 403}, {"[::1]:5678", "", 200},
	} {
		r := httptest.NewRequest("POST", "/api/schedule", strings.NewReader(`{"interval_minutes":0}`))
		r.RemoteAddr = tc.addr
		r.Header.Set("X-Forwarded-For", "127.0.0.1")
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		if rr.Code != tc.want {
			t.Errorf("unexpected access status %d", rr.Code)
		}
	}
	rr := doJSONReq(t, h, "GET", "/api/dashboard", nil)
	if rr.Code != 200 || !bytes.Contains(rr.Body.Bytes(), []byte(`"read_only":true`)) {
		t.Fatal("missing read-only indicator")
	}
}

func TestRedactionAndPartialProfile(t *testing.T) {
	s, st := newTestServer(t)
	p, err := st.LoadProfile()
	if err != nil {
		t.Fatal(err)
	}
	const fake = "mock-private-field"
	p.LLM.APIKey = fake
	p.Notify.EndpointOrKey = fake
	p.WealthSync.Password = fake
	if _, err := st.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveClaims([]model.ClaimRecord{{ID: "mock", WealthSyncError: fake}}); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	for _, path := range []string{"/api/dashboard", "/api/profile", "/api/claims?month=all"} {
		rr := doJSONReq(t, h, http.MethodGet, path, nil)
		if rr.Code != 200 || strings.Contains(rr.Body.String(), fake) {
			t.Fatal("unsafe public response")
		}
	}
	rr := doJSONReq(t, h, "PUT", "/api/profile", map[string]any{"min_amount": 2, "llm": map[string]string{"api_key": "********"}, "notify": map[string]string{"endpoint_or_key": ""}})
	p2, err := st.LoadProfile()
	if rr.Code != 200 || strings.Contains(rr.Body.String(), fake) || err != nil || p2.MinAmount != 2 || p2.LLM.APIKey != fake || p2.Notify.EndpointOrKey != fake || len(p2.Cards) != len(p.Cards) {
		t.Fatal("partial update lost settings or leaked data")
	}
}

func TestHistoryAndReadRoundTrip(t *testing.T) {
	s, st := newTestServer(t)
	it := model.PromoItem{ID: "a", Title: "工行深圳二类领8元，今天截止", FetchedAt: "2025-04-03 12:00:00", AlsoSeen: []string{"模拟来源"}}
	if _, err := st.SaveItems([]model.PromoItem{it}, 0); err != nil {
		t.Fatal(err)
	}
	for _, v := range []bool{true, false} {
		if doJSONReq(t, s.Handler(), "PUT", "/api/items/a/read", map[string]bool{"read": v}).Code != 200 {
			t.Fatal("read failed")
		}
		if doJSONReq(t, s.Handler(), "POST", "/api/items/recompute", nil).Code != 200 {
			t.Fatal("recompute failed")
		}
		got, err := st.LoadItems()
		if err != nil || len(got) != 1 || got[0].Read != v || len(got[0].AlsoSeen) != 1 || got[0].FetchedAt != it.FetchedAt || !strings.HasPrefix(got[0].ExpiresAt, "2025-04-03") {
			t.Fatal("lost state or changed deadline")
		}
	}
	if err := os.WriteFile(st.ItemsFile, []byte("["), 0600); err != nil {
		t.Fatal(err)
	}
	res := doJSONReq(t, s.Handler(), "PUT", "/api/items/a/read", map[string]bool{"read": true})
	if res.Code != 500 || strings.Contains(res.Body.String(), st.BaseDir) {
		t.Fatal("invalid storage error")
	}
	if k := periodKey(time.Date(2025, 12, 29, 12, 0, 0, 0, time.UTC), "weekly"); k != "2026-W01" {
		t.Fatal(k)
	}
}

func TestSummaryRoundingAndLegacyDates(t *testing.T) {
	records := []model.ClaimRecord{
		{RecordDate: "2024-02-29", Status: "sold", ActualIncomeYuan: 10.075, CostYuan: 0.005},
		{RecordDate: "2024-02-29", Status: "pending", FaceValueYuan: 10.075},
		{RecordDate: "2024-02-30", Status: "sold", ActualIncomeYuan: 50},
		{RecordDate: "", Status: "sold", ActualIncomeYuan: 10},
		{RecordDate: "2024-01-01", Status: "expired", CostYuan: 1.1},
	}
	got := computeClaimsSummary(records, "2024-02")
	if got.MonthCount != 2 || got.TotalCount != 3 || got.MonthRealizedYuan != 10.07 || got.TotalRealizedYuan != 8.97 || got.MonthPendingFaceYuan != 10.08 {
		t.Fatal("inconsistent monetary or date aggregation")
	}
}
