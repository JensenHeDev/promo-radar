package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	promoradar "promo-radar"
	"promo-radar/internal/model"
	"promo-radar/internal/storage"
	"promo-radar/internal/wealth"
)

func newTestServer(t *testing.T) (*Server, *storage.Store) {
	t.Helper()
	st := storage.New(t.TempDir())
	srv := New(st, wealth.NewClient(nil), promoradar.StaticFS)
	srv.NotifyFn = func(_ model.NotifyConfig, _ []model.PromoItem) int { return 0 }
	return srv, st
}

func doJSONReq(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestRunOnceScheduleGating(t *testing.T) {
	if IsNightHours(time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)) {
		t.Fatal("12:00 should not be night")
	}
	if !IsNightHours(time.Date(2026, 12, 22, 23, 45, 0, 0, time.Local)) {
		t.Fatal("23:45 should be night")
	}
	if !IsNightHours(time.Date(2026, 12, 23, 3, 15, 0, 0, time.Local)) {
		t.Fatal("03:15 should be night")
	}

	ok, night := ShouldRunNow(5, time.Date(2026, 12, 22, 14, 12, 0, 0, time.Local), false)
	if !ok || night {
		t.Fatalf("14:12 got (%v, %v)", ok, night)
	}
	ok, night = ShouldRunNow(5, time.Date(2026, 12, 23, 2, 12, 0, 0, time.Local), false)
	if ok || !night {
		t.Fatalf("02:12 got (%v, %v)", ok, night)
	}
	ok, night = ShouldRunNow(5, time.Date(2026, 12, 23, 2, 31, 0, 0, time.Local), false)
	if !ok || !night {
		t.Fatalf("02:31 got (%v, %v)", ok, night)
	}
	ok, night = ShouldRunNow(0, time.Date(2026, 12, 22, 14, 12, 0, 0, time.Local), false)
	if ok || night {
		t.Fatalf("0 interval got (%v, %v)", ok, night)
	}
	ok, night = ShouldRunNow(0, time.Date(2026, 12, 22, 14, 12, 0, 0, time.Local), true)
	if !ok || night {
		t.Fatalf("force got (%v, %v)", ok, night)
	}
}

func TestCoreEndpoints(t *testing.T) {
	srv, st := newTestServer(t)
	profile := storage.DefaultProfile()
	profile.Cards = []model.CardAccount{{ID: "test-card", Bank: "招商银行", Region: "北京", Tier: "二类"}}
	if _, err := st.SaveProfile(profile); err != nil {
		t.Fatal("cannot seed test wallet")
	}
	h := srv.Handler()

	rrHome := doJSONReq(t, h, http.MethodGet, "/", nil)
	if rrHome.Code != http.StatusOK ||
		!strings.Contains(rrHome.Body.String(), `name="referrer" content="no-referrer"`) ||
		!strings.Contains(rrHome.Body.String(), `value="wxpusher"`) {
		t.Fatalf("unexpected home response code=%d", rrHome.Code)
	}

	rrDash := doJSONReq(t, h, http.MethodGet, "/api/dashboard", nil)
	if rrDash.Code != http.StatusOK {
		t.Fatalf("dashboard status=%d", rrDash.Code)
	}
	var dash map[string]any
	if err := json.Unmarshal(rrDash.Body.Bytes(), &dash); err != nil {
		t.Fatal(err)
	}
	if _, ok := dash["unheld_bank_stats"]; !ok {
		t.Fatal("missing unheld_bank_stats")
	}
	stats := dash["stats"].(map[string]any)
	if _, ok := stats["bank_count"]; !ok {
		t.Fatal("missing stats.bank_count")
	}
	if _, ok := stats["unheld_bank_count"]; !ok {
		t.Fatal("missing stats.unheld_bank_count")
	}

	rrSched := doJSONReq(t, h, http.MethodPost, "/api/schedule", map[string]int{"interval_minutes": 10})
	if rrSched.Code != http.StatusOK {
		t.Fatalf("schedule status=%d", rrSched.Code)
	}
	var schedResp map[string]any
	_ = json.Unmarshal(rrSched.Body.Bytes(), &schedResp)
	if int(schedResp["scan_interval_minutes"].(float64)) != 10 {
		t.Fatalf("unexpected interval: %v", schedResp)
	}

	rrICS := doJSONReq(t, h, http.MethodGet, "/api/recurring/export.ics", nil)
	if rrICS.Code != http.StatusOK || !strings.Contains(rrICS.Body.String(), "BEGIN:VCALENDAR") {
		t.Fatalf("ics status=%d", rrICS.Code)
	}

	rrIng := doJSONReq(t, h, http.MethodPost, "/api/ingest", map[string]any{
		"text":           "测试群主 18:00\n北京招行二类领8元立减金",
		"source":         "qinfeng",
		"source_label":   "清风线报",
		"split_messages": true,
	})
	if rrIng.Code != http.StatusOK {
		t.Fatalf("ingest status=%d", rrIng.Code)
	}
	var ingData map[string]any
	_ = json.Unmarshal(rrIng.Body.Bytes(), &ingData)
	if int(ingData["matched"].(float64)) != 1 {
		t.Fatalf("expected matched=1, got %v", ingData)
	}
}

func TestClaimsCRUDSettleAndSyncAll(t *testing.T) {
	srv, st := newTestServer(t)
	h := srv.Handler()
	date := time.Now().Format(time.DateOnly)
	curMonth := date[:7]

	r1 := doJSONReq(t, h, http.MethodPost, "/api/claims", map[string]any{
		"record_date":        date,
		"title":              "工行微信立减金",
		"bank_or_platform":   "工商银行",
		"wool_type":          "instant_discount",
		"status":             "sold",
		"cost_yuan":          1.0,
		"face_value_yuan":    5.0,
		"actual_income_yuan": 5.0,
	})
	if r1.Code != http.StatusOK {
		t.Fatalf("c1 status=%d", r1.Code)
	}
	var r1Body struct {
		Claim model.ClaimRecord `json:"claim"`
	}
	_ = json.Unmarshal(r1.Body.Bytes(), &r1Body)

	r2 := doJSONReq(t, h, http.MethodPost, "/api/claims", map[string]any{
		"record_date":        date,
		"title":              "招行待核销券",
		"bank_or_platform":   "招商银行",
		"wool_type":          "coupon",
		"status":             "pending",
		"cost_yuan":          0.0,
		"face_value_yuan":    10.0,
		"actual_income_yuan": 0.0,
	})
	if r2.Code != http.StatusOK {
		t.Fatalf("c2 status=%d", r2.Code)
	}
	var r2Body struct {
		Claim model.ClaimRecord `json:"claim"`
	}
	_ = json.Unmarshal(r2.Body.Bytes(), &r2Body)

	rList := doJSONReq(t, h, http.MethodGet, "/api/claims?month="+curMonth, nil)
	if rList.Code != http.StatusOK {
		t.Fatalf("list status=%d", rList.Code)
	}
	var listBody struct {
		Summary model.ClaimsSummary `json:"summary"`
	}
	_ = json.Unmarshal(rList.Body.Bytes(), &listBody)
	if listBody.Summary.MonthRealizedYuan != 4.0 || listBody.Summary.MonthPendingFaceYuan != 10.0 || listBody.Summary.MonthCount != 2 || len(listBody.Summary.BankBreakdown) != 2 {
		t.Fatalf("unexpected summary: %+v", listBody.Summary)
	}

	rSettle := doJSONReq(t, h, http.MethodPost, "/api/claims/"+r2Body.Claim.ID+"/settle", map[string]any{})
	if rSettle.Code != http.StatusOK {
		t.Fatalf("settle status=%d", rSettle.Code)
	}
	var settleBody struct {
		Claim   model.ClaimRecord   `json:"claim"`
		Summary model.ClaimsSummary `json:"summary"`
	}
	_ = json.Unmarshal(rSettle.Body.Bytes(), &settleBody)
	if settleBody.Claim.Status != "sold" || settleBody.Summary.MonthRealizedYuan != 14.0 || settleBody.Summary.MonthPendingFaceYuan != 0.0 {
		t.Fatalf("unexpected settle: %+v", settleBody)
	}

	rDel := doJSONReq(t, h, http.MethodDelete, "/api/claims/"+r1Body.Claim.ID, nil)
	if rDel.Code != http.StatusOK {
		t.Fatalf("delete status=%d", rDel.Code)
	}
	var delBody struct {
		Summary model.ClaimsSummary `json:"summary"`
	}
	_ = json.Unmarshal(rDel.Body.Bytes(), &delBody)
	if delBody.Summary.MonthRealizedYuan != 10.0 {
		t.Fatalf("unexpected summary after delete: %+v", delBody.Summary)
	}

	// Sync-all with mock wealth server
	syncCalls := 0
	mockWealth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			http.SetCookie(w, &http.Cookie{Name: "pw_session", Value: "tok1"})
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
			return
		}
		if r.URL.Path == "/api/wool-records" {
			syncCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "id": 100 + syncCalls})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockWealth.Close()
	srv.Wealth = wealth.NewClient(mockWealth.Client())

	prof, _ := st.LoadProfile()
	prof.WealthSync = model.WealthSyncConfig{
		Enabled:  true,
		BaseURL:  mockWealth.URL,
		Username: "mock-user",
		Password: "secret",
		AutoSync: false,
	}
	_, _ = st.SaveProfile(prof)

	rSyncAll := doJSONReq(t, h, http.MethodPost, "/api/claims/sync-all", nil)
	if rSyncAll.Code != http.StatusOK {
		t.Fatalf("sync-all status=%d", rSyncAll.Code)
	}
	var syncRes map[string]any
	_ = json.Unmarshal(rSyncAll.Body.Bytes(), &syncRes)
	if int(syncRes["synced"].(float64)) != 1 || syncCalls != 1 {
		t.Fatalf("expected 1 sync, got res=%v calls=%d", syncRes, syncCalls)
	}
}

func TestProfilePasswordMaskingAndPreservation(t *testing.T) {
	srv, st := newTestServer(t)
	h := srv.Handler()

	rGet := doJSONReq(t, h, http.MethodGet, "/api/profile", nil)
	var prof model.UserProfile
	_ = json.Unmarshal(rGet.Body.Bytes(), &prof)
	prof.WealthSync = model.WealthSyncConfig{
		Enabled:  true,
		BaseURL:  "https://wealth.example.com",
		Username: "mock-user",
		Password: "mock-placeholder",
		AutoSync: true,
	}
	rPut1 := doJSONReq(t, h, http.MethodPut, "/api/profile", prof)
	if rPut1.Code != http.StatusOK {
		t.Fatalf("put1 status=%d", rPut1.Code)
	}
	var put1Body struct {
		Profile model.UserProfile `json:"profile"`
	}
	_ = json.Unmarshal(rPut1.Body.Bytes(), &put1Body)
	if put1Body.Profile.WealthSync.Password != "********" {
		t.Fatal("expected masked password")
	}

	rGet2 := doJSONReq(t, h, http.MethodGet, "/api/profile", nil)
	var prof2 model.UserProfile
	_ = json.Unmarshal(rGet2.Body.Bytes(), &prof2)
	if prof2.WealthSync.Password != "********" {
		t.Fatal("expected masked password on GET")
	}

	prof2.MinAmount = 0.0
	_ = doJSONReq(t, h, http.MethodPut, "/api/profile", prof2)
	stored, _ := st.LoadProfile()
	if stored.WealthSync.Password != "mock-placeholder" {
		t.Fatal("expected preserved password")
	}
}
