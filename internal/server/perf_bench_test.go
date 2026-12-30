package server

import (
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	promoradar "promo-radar"
	"promo-radar/internal/filter"
	"promo-radar/internal/model"
	"promo-radar/internal/storage"
	"promo-radar/internal/wealth"
)

func seedSyntheticStore(t testing.TB, itemCount, claimCount int) *storage.Store {
	t.Helper()
	st := storage.New(t.TempDir())
	if err := st.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	items := make([]model.PromoItem, itemCount)
	verdicts := []string{"matched", "maybe", "unheld", "filtered"}
	cats := []string{"bank", "vx", "cash_alipay", "other", "unheld_bank"}
	for i := range items {
		amt := float64((i%20)+1) * 1.5
		items[i] = model.PromoItem{
			ID:              fmt.Sprintf("item-%05d", i),
			Source:          "kanong",
			Title:           fmt.Sprintf("工商银行 微信立减金满10减%.1f元 活动测试 #%d", amt, i),
			Body:            fmt.Sprintf("路径：工商银行App-任务中心-微信立减金，限深圳/全国地区参与，活动编号 %d", i),
			URL:             fmt.Sprintf("https://example.com/thread/%d", i),
			DetectedBanks:   []string{"工商银行"},
			DetectedRegions: []string{"全国"},
			Category:        cats[i%len(cats)],
			Verdict:         verdicts[i%len(verdicts)],
			EstimatedAmount: &amt,
			SuggestedPath:   "工商银行App -> 任务中心 -> 立减金",
			Images:          []string{"/static/favicon.svg"},
			AlsoSeen:        []string{"qinfeng"},
		}
	}
	if _, err := st.SaveItems(items, 0); err != nil {
		t.Fatal(err)
	}
	claims := make([]model.ClaimRecord, claimCount)
	for i := range claims {
		claims[i] = model.ClaimRecord{
			ID:               fmt.Sprintf("claim-%04d", i),
			SourceItemID:     fmt.Sprintf("item-%05d", i),
			Title:            fmt.Sprintf("立减金核销记录 #%d", i),
			BankOrPlatform:   "工商银行",
			FaceValueYuan:    5.0,
			ActualIncomeYuan: 4.8,
			Status:           "sold",
			RecordDate:       "2026-12-30",
		}
	}
	if _, err := st.SaveClaims(claims); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestBaselineMetricsReport(t *testing.T) {
	st := seedSyntheticStore(t, 3000, 300)
	srv := New(st, wealth.NewClient(nil), promoradar.StaticFS)
	h := srv.Handler()

	req := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", rec.Code)
	}
	wireBytes := rec.Body.Len()
	rawBytes := wireBytes
	if strings.Contains(rec.Header().Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		defer gz.Close()
		b, err := io.ReadAll(gz)
		if err != nil {
			t.Fatal(err)
		}
		rawBytes = len(b)
	}
	t.Logf("Dashboard 3000 items: wireBytes=%d rawBytes=%d encoding=%q", wireBytes, rawBytes, rec.Header().Get("Content-Encoding"))
}

func BenchmarkDashboard_3000Items(b *testing.B) {
	st := seedSyntheticStore(b, 3000, 300)
	srv := New(st, wealth.NewClient(nil), promoradar.StaticFS)
	h := srv.Handler()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/dashboard", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("status=%d", rec.Code)
		}
	}
}

func BenchmarkLoadItems_3000Items_Warm(b *testing.B) {
	st := seedSyntheticStore(b, 3000, 0)
	if _, err := st.LoadItems(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.LoadItems(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSaveItems_3000Items(b *testing.B) {
	st := seedSyntheticStore(b, 3000, 0)
	items, err := st.LoadItems()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := st.SaveItems(items, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEvaluatePromo_3000Items(b *testing.B) {
	st := seedSyntheticStore(b, 3000, 0)
	profile, err := st.LoadProfile()
	if err != nil {
		b.Fatal(err)
	}
	items, err := st.LoadItems()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j := range items {
			_ = filter.EvaluatePromo(filter.EvalInput{
				Title:   items[j].Title,
				Body:    items[j].Body,
				Source:  items[j].Source,
				Profile: profile,
			})
		}
	}
}
