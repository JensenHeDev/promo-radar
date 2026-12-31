package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"promo-radar/internal/crawler"
	"promo-radar/internal/filter"
	"promo-radar/internal/model"
	"promo-radar/internal/storage"
)

func TestReplacingCardsDoesNotReuseOldAccountFields(t *testing.T) {
	s, st := newTestServer(t)
	p := storage.DefaultProfile()
	p.Cards = []model.CardAccount{{ID: "old", Bank: "工行", Tier: "一类", Province: "广东"}}
	if _, err := st.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	res := relayRequest(h, "PUT", "/api/profile", `{"cards":[{"bank":"招行","region":"上海"}]}`)
	p, err := st.LoadProfile()
	if err != nil || res.Code != 200 || len(p.Cards) != 1 || p.Cards[0].ID != "" || p.Cards[0].Province != "" || p.Cards[0].Tier != "" {
		t.Fatal("replacement inherited fields from previous card")
	}
	if relayRequest(h, "PUT", "/api/profile", `{"min_amount":1}`).Code != 200 {
		t.Fatal("partial save failed")
	}
	p, err = st.LoadProfile()
	if err != nil || len(p.Cards) != 1 {
		t.Fatal("omitted cards were cleared")
	}
}

func TestScanUsesProfileAtCommit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		s := relayServer(t, relaySource{"test", func(ctx context.Context, _ []model.PromoItem) crawler.ScanResult {
			<-release
			return crawler.ScanResult{NewItems: []model.PromoItem{
				filter.EvaluatePromo(filter.EvalInput{Title: "招行领5元", ItemID: "fresh"}),
			}}
		}})
		var notified bool
		s.NotifyFn = func(cfg model.NotifyConfig, items []model.PromoItem) int {
			notified = cfg.MinPushAmount == 2 && len(items) == 1 && items[0].Verdict == "matched"
			return 0
		}
		h := s.Handler()
		done := make(chan int, 1)
		go func() { done <- relayRequest(h, "POST", "/api/scan/all", "").Code }()
		synctest.Wait()
		res := relayRequest(h, "PUT", "/api/profile", `{"cards":[{"bank":"招行","region":"上海","tier":"信用卡"}],"notify":{"min_push_amount":2}}`)
		close(release)
		if <-done != 200 || res.Code != 200 {
			t.Fatal("scan or update failed")
		}
		rows, err := storage.New(s.Store.BaseDir).LoadItems()
		if err != nil || len(rows) != 1 || rows[0].Verdict != "matched" || !notified {
			t.Fatal("scan committed or notified against obsolete wallet")
		}
	})
}

func TestProfileRecomputeFailurePreservesSettings(t *testing.T) {
	s, st := newTestServer(t)
	if _, err := st.LoadProfile(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveItems([]model.PromoItem{{ID: "row", Title: "模拟活动"}}, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(st.ItemsFile+".bak", 0700); err != nil {
		t.Fatal(err)
	}
	res := relayRequest(s.Handler(), "PUT", "/api/profile", `{"min_amount":13,"scan_interval_minutes":60}`)
	got, err := st.LoadProfile()
	if res.Code != 500 || err != nil || got.MinAmount != 0 || got.ScanIntervalMinutes != 0 || s.getScheduleVer() != 0 {
		t.Error("failed recompute changed profile or scheduler")
	}
}

func TestPromoteEditDeleteAndPromoteAgain(t *testing.T) {
	s, st := newTestServer(t)
	if _, err := st.SaveItems([]model.PromoItem{{ID: "original", Title: "模拟活动"}}, 0); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	const promote = "/api/items/original/promote"
	res := relayRequest(h, "POST", promote, "{}")
	var data struct{ Benefit model.RecurringBenefit }
	if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &data) != nil {
		t.Fatal("promote failed")
	}
	path := "/api/recurring/" + data.Benefit.ID
	if relayRequest(h, "PUT", path, `{"title":"改名","cycle":"daily"}`).Code != 200 {
		t.Fatal("edit failed")
	}
	if relayRequest(h, "DELETE", path, "").Code != 200 {
		t.Fatal("delete failed")
	}
	rows, err := storage.New(st.BaseDir).LoadItems()
	if err != nil || rows[0].PromotedToRecurring || relayRequest(h, "POST", promote, "{}").Code != 200 {
		t.Fatal("deleting a benefit left its source item permanently marked")
	}
}

func TestNotificationReceiptSurvivesConcurrentRead(t *testing.T) {
	s := relayServer(t, relaySource{"test", func(context.Context, []model.PromoItem) crawler.ScanResult {
		return crawler.ScanResult{NewItems: []model.PromoItem{{ID: "one", Title: "模拟活动", Verdict: "matched"}}}
	}})
	h := s.Handler()
	s.NotifyFn = func(_ model.NotifyConfig, items []model.PromoItem) int {
		if relayRequest(h, "PUT", "/api/items/one/read", `{"read":true}`).Code != 200 {
			t.Fatal("read failed")
		}
		items[0].Pushed = true
		return 1
	}
	res := relayRequest(h, "POST", "/api/scan/all", "")
	got, err := storage.New(s.Store.BaseDir).LoadItems()
	if res.Code != 200 || err != nil || len(got) != 1 || !got[0].Read || !got[0].Pushed {
		t.Fatal("scan lost notification receipt or concurrent edit")
	}
}

func TestRemoteDeleteFailureKeepsClaim(t *testing.T) {
	s, st := newTestServer(t)
	var requests atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(503)
	}))
	defer mock.Close()
	p := storage.DefaultProfile()
	p.WealthSync = model.WealthSyncConfig{Enabled: true, AutoSync: true, BaseURL: mock.URL, Username: "fixture"}
	s.Wealth.SetCachedCookie(mock.URL, "fixture", "mock")
	if _, err := st.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	id := 12
	if _, err := st.SaveClaims([]model.ClaimRecord{{ID: "local", Title: "模拟记录", WealthSyncID: &id}}); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	res := relayRequest(h, "DELETE", "/api/claims/local", "")
	got, err := st.LoadClaims()
	if res.Code < 400 || err != nil || len(got) != 1 || requests.Load() != 1 || strings.Contains(res.Body.String(), mock.URL) {
		t.Fatal("failed remote delete lost the local record or reported success")
	}
	p.WealthSync.AutoSync = false
	if _, err := st.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	if relayRequest(h, "DELETE", "/api/claims/local", "").Code != 200 || requests.Load() != 1 {
		t.Fatal("manual mode invoked automatic deletion")
	}
}
