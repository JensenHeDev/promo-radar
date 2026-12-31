package server

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"

	"fmt"
	"io"
	"io/fs"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"

	"strings"
	"sync"
	"time"

	"promo-radar/internal/crawler"
	"promo-radar/internal/filter"
	"promo-radar/internal/ics"
	"promo-radar/internal/model"
	"promo-radar/internal/notify"
	"promo-radar/internal/storage"
	"promo-radar/internal/wealth"
)

// Server serves the Promo Radar HTTP API, static UI, and embedded scheduler.
type Server struct {
	Store                      *storage.Store
	Wealth                     *wealth.Client
	StaticFS                   fs.FS
	scanMu                     sync.Mutex
	writeMu, claimMu, enrichMu sync.Mutex
	sources                    []crawler.Source
	LANReadOnly                bool
	events                     eventHub
	infoMu                     sync.RWMutex
	schedMu                    sync.Mutex
	schedVer                   int
	scheduleCh                 chan struct{}
	lastInfo                   model.ScanInfo
	NotifyFn                   func(cfg model.NotifyConfig, items []model.PromoItem) int
	ShutdownFn                 func()
	mux                        *http.ServeMux
}

// New creates a configured Server.
func New(store *storage.Store, wealthCli *wealth.Client, staticFS fs.FS) *Server {
	if wealthCli == nil {
		wealthCli = wealth.NewClient(nil)
	}
	s := &Server{
		Store:      store,
		sources:    crawler.Sources(),
		Wealth:     wealthCli,
		StaticFS:   staticFS,
		scheduleCh: make(chan struct{}, 8),
		lastInfo: model.ScanInfo{
			Owner:           "go_embedded",
			IntervalMinutes: 5,
			Errors:          []string{},
		},
		NotifyFn: notify.NotifyMatchedItems,
	}
	s.mux = s.buildMux()
	return s
}

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return w
	},
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz *gzip.Writer
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	return g.gz.Write(b)
}

func shouldGzipPath(path string) bool {
	if path == "/api/events" || path == "/favicon.ico" {
		return false
	}
	lower := strings.ToLower(path)
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".ico", ".woff2"} {
		if strings.HasSuffix(lower, ext) {
			return false
		}
	}
	return true
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !shouldGzipPath(r.URL.Path) || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		gz := gzipWriterPool.Get().(*gzip.Writer)
		gz.Reset(w)
		defer func() {
			_ = gz.Close()
			gz.Reset(io.Discard)
			gzipWriterPool.Put(gz)
		}()
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		w.Header().Del("Content-Length")
		next.ServeHTTP(&gzipResponseWriter{ResponseWriter: w, gz: gz}, r)
	})
}

// Handler returns the HTTP handler for the server.
func (s *Server) Handler() http.Handler {
	guard := http.NewCrossOriginProtection()
	guard.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeError(w, 403, "不允许跨站修改") }))
	return gzipMiddleware(guard.Handler(http.HandlerFunc(s.serve)))
}

func (s *Server) buildMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /favicon.ico", s.handleFavicon)
	if s.StaticFS != nil {
		mux.Handle("GET /static/", http.FileServer(http.FS(s.StaticFS)))
	}

	mux.HandleFunc("GET /api/dashboard", s.handleDashboard)
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("PUT /api/items/{item_id}/read", s.handleRead)
	mux.HandleFunc("POST /api/scan/{source}", s.handleScan)
	mux.HandleFunc("POST /api/schedule", s.handleUpdateSchedule)
	mux.HandleFunc("POST /api/items/enrich-missing", s.handleEnrich)
	mux.HandleFunc("POST /api/items/{item_id}/enrich", s.handleEnrich)
	mux.HandleFunc("POST /api/ingest", s.handleIngestText)
	mux.HandleFunc("POST /api/ingest/inbox", s.handleIngestInbox)
	mux.HandleFunc("POST /api/items/recompute", s.handleRecomputeItems)
	mux.HandleFunc("POST /api/items/{item_id}/promote", s.handlePromoteItem)
	mux.HandleFunc("DELETE /api/items/{item_id}", s.handleDeleteItem)
	mux.HandleFunc("GET /api/profile", s.handleGetProfile)
	mux.HandleFunc("PUT /api/profile", s.handleUpdateProfile)
	mux.HandleFunc("GET /api/recurring", s.handleListRecurring)
	mux.HandleFunc("POST /api/recurring", s.handleCreateRecurring)
	mux.HandleFunc("PUT /api/recurring/{benefit_id}", s.handleUpdateRecurring)
	mux.HandleFunc("DELETE /api/recurring/{benefit_id}", s.handleDeleteRecurring)
	mux.HandleFunc("POST /api/recurring/{benefit_id}/toggle-claim", s.handleToggleClaim)
	mux.HandleFunc("GET /api/recurring/export.ics", s.handleExportICS)
	mux.HandleFunc("POST /api/notify/test", s.handleNotifyTest)
	mux.HandleFunc("GET /api/claims", s.handleListClaims)
	mux.HandleFunc("POST /api/claims", s.handleCreateClaim)
	mux.HandleFunc("PUT /api/claims/{claim_id}", s.handleUpdateClaim)
	mux.HandleFunc("POST /api/claims/{claim_id}/settle", s.handleSettleClaim)
	mux.HandleFunc("DELETE /api/claims/{claim_id}", s.handleDeleteClaim)
	mux.HandleFunc("POST /api/claims/sync-all", s.handleSyncAllClaims)
	mux.HandleFunc("POST /api/wealth-sync/test", s.handleWealthSyncTest)
	mux.HandleFunc("POST /internal/shutdown", s.handleInternalShutdown)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, detail string) {
	if status >= 500 {
		detail = "无法完成操作，请检查数据文件与备份"
	}
	writeJSON(w, status, map[string]string{"detail": detail, "code": strings.ReplaceAll(strings.ToLower(http.StatusText(status)), " ", "_")})
}

func decodeOptionalJSON(r *http.Request, dst any) (bool, error) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return false, err
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return false, nil
	}
	if err := json.Unmarshal([]byte(trimmed), dst); err != nil {
		return true, err
	}
	return true, nil
}

func newHexID(prefix string, nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func truncRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// IsNightHours returns true between 23:30 and 08:00 local time.
func IsNightHours(t time.Time) bool {
	mins := t.Hour()*60 + t.Minute()
	return mins >= (23*60+30) || mins < (8*60)
}

// ShouldRunNow returns (shouldRun, isNight) matching scripts/run_once.py.
func ShouldRunNow(intervalMinutes int, t time.Time, force bool) (bool, bool) {
	night := IsNightHours(t)
	if force {
		return true, night
	}
	if intervalMinutes <= 0 {
		return false, night
	}
	if night {
		return (t.Minute()%30 < 5), true
	}
	return true, false
}

func effectiveIntervalMinutes(profile model.UserProfile, now time.Time) (int, bool) {
	base := profile.ScanIntervalMinutes
	if base < 0 {
		base = 0
	}
	night := IsNightHours(now)
	if base == 0 {
		return 0, night
	}
	if night {
		return 30, true
	}
	return base, false
}

// CurrentPeriodKey returns YYYY-MM, YYYY-Www, or YYYY-MM-DD for a cycle.
func CurrentPeriodKey(cycle string) string { return periodKey(time.Now(), cycle) }
func periodKey(now time.Time, cycle string) string {
	switch cycle {
	case "weekly":
		yr, wk := now.ISOWeek()
		return fmt.Sprintf("%d-W%02d", yr, wk)
	case "daily":
		return now.Format("2006-01-02")
	default:
		return now.Format("2006-01")
	}
}

func claimPNLYuan(c model.ClaimRecord) float64 {
	if c.Status == "sold" {
		return round2(model.Money(c.ActualIncomeYuan) - model.Money(c.CostYuan))
	}
	if c.Status == "expired" {
		return -model.Money(c.CostYuan)
	}
	return 0.0
}

func computeClaimsSummary(claims []model.ClaimRecord, monthKey string) model.ClaimsSummary {
	today := CurrentPeriodKey("daily")
	curMonth := today[:7]
	monthsSet := map[string]bool{curMonth: true}

	monthCount, totalCount := 0, 0
	totalRealized, totalPendingFace := 0.0, 0.0
	unsyncedCount := 0
	monthRealized := 0.0
	monthPendingFace := 0.0
	bankAgg := map[string]*model.BankBreakdown{}

	for _, c := range claims {
		if c.WealthSyncStatus != "synced" {
			unsyncedCount++
		}
		if _, err := time.Parse(time.DateOnly, c.RecordDate); err != nil || c.RecordDate > today {
			continue
		}
		monthsSet[c.RecordDate[:7]] = true
		pnl := claimPNLYuan(c)
		pend := 0.0
		if c.Status == "pending" {
			pend = model.Money(c.FaceValueYuan)
		}
		totalCount++
		totalRealized = round2(totalRealized + pnl)
		totalPendingFace = round2(totalPendingFace + pend)
		if monthKey != "all" && !strings.HasPrefix(c.RecordDate, monthKey) {
			continue
		}
		monthCount++
		monthRealized = round2(monthRealized + pnl)
		monthPendingFace = round2(monthPendingFace + pend)

		bname := strings.TrimSpace(c.BankOrPlatform)
		if bname == "" {
			bname = "通用"
		}
		entry, ok := bankAgg[bname]
		if !ok {
			entry = &model.BankBreakdown{Bank: bname}
			bankAgg[bname] = entry
		}
		entry.Count++
		entry.RealizedYuan = round2(entry.RealizedYuan + pnl)
		entry.PendingFaceYuan = round2(entry.PendingFaceYuan + pend)
	}

	availableMonths := make([]string, 0, len(monthsSet))
	for month := range monthsSet {
		availableMonths = append(availableMonths, month)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(availableMonths)))
	bankBreakdown := make([]model.BankBreakdown, 0, len(bankAgg))
	for _, v := range bankAgg {
		bankBreakdown = append(bankBreakdown, *v)
	}
	sort.Slice(bankBreakdown, func(i, j int) bool {
		if bankBreakdown[i].RealizedYuan != bankBreakdown[j].RealizedYuan {
			return bankBreakdown[i].RealizedYuan > bankBreakdown[j].RealizedYuan
		}
		return bankBreakdown[i].Count > bankBreakdown[j].Count
	})

	return model.ClaimsSummary{
		Month:                monthKey,
		MonthRealizedYuan:    monthRealized,
		MonthPendingFaceYuan: monthPendingFace,
		MonthCount:           monthCount,
		TotalRealizedYuan:    totalRealized,
		TotalPendingFaceYuan: totalPendingFace,
		TotalCount:           totalCount,
		UnsyncedCount:        unsyncedCount,
		AvailableMonths:      availableMonths,
		BankBreakdown:        bankBreakdown,
	}
}

func maskProfile(profile model.UserProfile) model.UserProfile {
	out := profile
	if out.LLM.APIKey != "" {
		out.LLM.APIKey = "********"
	}
	if out.Notify.EndpointOrKey != "" {
		out.Notify.EndpointOrKey = "********"
	}
	if out.WealthSync.Password != "" {
		out.WealthSync.Password = "********"
	}
	out.Normalize()
	return out
}

func publicClaim(c model.ClaimRecord) model.ClaimRecord {
	if c.WealthSyncError != "" {
		c.WealthSyncError = "同步失败，请检查服务配置"
	}
	return c
}
func sanitizeSyncErrors(claims []model.ClaimRecord) {
	for i := range claims {
		claims[i] = publicClaim(claims[i])
	}
}

func applyClaimSyncResult(claim *model.ClaimRecord, res wealth.SyncResult) {
	if res.OK {
		claim.WealthSyncStatus = "synced"
		claim.WealthSyncError = ""
		if res.RemoteID != nil {
			v := *res.RemoteID
			claim.WealthSyncID = &v
		}
	} else {
		claim.WealthSyncStatus = "failed"
		claim.WealthSyncError = "同步失败，请检查服务配置"
	}
}

func (s *Server) maybeNotify(profile model.UserProfile, items []model.PromoItem) int {
	if len(items) == 0 {
		return 0
	}
	cfg := profile.Notify
	if IsNightHours(time.Now()) {
		cfg.DesktopToast = false
	}
	return s.NotifyFn(cfg, items)
}

func (s *Server) notifyScheduleChange() {
	s.schedMu.Lock()
	s.schedVer++
	s.schedMu.Unlock()
	select {
	case s.scheduleCh <- struct{}{}:
	default:
	}
}

func (s *Server) getScheduleVer() int {
	s.schedMu.Lock()
	defer s.schedMu.Unlock()
	return s.schedVer
}

// RunOnce executes a single scan cycle (used by --once CLI mode).
func (s *Server) RunOnce(force bool) int {
	if err := s.Store.EnsureDirs(); err != nil {
		return 1
	}
	profile, err := s.Store.LoadProfile()
	if err != nil {
		_ = s.Store.AppendCronLog("ERROR 数据读取或抓取失败")
		return 1
	}
	goRun, night := ShouldRunNow(profile.ScanIntervalMinutes, time.Now(), force)
	if !goRun {
		return 0
	}

	s.scanMu.Lock()
	defer s.scanMu.Unlock()

	res, err := s.scan(context.Background(), s.sources, true)
	if err != nil {
		_ = s.Store.AppendCronLog("ERROR 数据读取或抓取失败")
		return 1
	}

	_ = s.Store.WriteCronStatus(map[string]any{
		"owner":           "go_embedded",
		"last_scan_at":    res["last_scan_at"],
		"fetched_threads": res["fetched_threads"],
		"new_count":       res["new_count"],
		"matched_new":     res["matched_new"],
		"pushed_count":    res["pushed_count"],
		"is_night_mode":   night,
		"errors":          res["errors"],
	})

	errs, _ := res["errors"].([]string)
	errPart := ""
	if len(errs) > 0 {
		errPart = fmt.Sprintf(" errors=%d", len(errs))
	}
	_ = s.Store.AppendCronLog(fmt.Sprintf(
		"OK fetched=%v new=%v matched=%v pushed=%v%s",
		res["fetched_threads"], res["new_count"], res["matched_new"], res["pushed_count"], errPart,
	))
	return 0
}

// StartScheduler runs the embedded auto-scan loop until ctx is canceled.
func (s *Server) StartScheduler(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		ver := s.getScheduleVer()
		profile, err := s.Store.LoadProfile()
		if err != nil {
			s.infoMu.Lock()
			s.lastInfo.Errors = []string{"加载配置失败"}
			s.infoMu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Second):
				continue
			}
		}

		effInterval, isNight := effectiveIntervalMinutes(profile, time.Now())
		s.infoMu.Lock()
		s.lastInfo.Owner = "go_embedded"
		s.lastInfo.IntervalMinutes = effInterval
		s.lastInfo.IsNightMode = isNight
		if effInterval <= 0 {
			s.lastInfo.NextScanAt = nil
		} else {
			nextStr := time.Now().Add(time.Duration(effInterval) * time.Minute).Format("15:04")
			s.lastInfo.NextScanAt = &nextStr
		}
		s.infoMu.Unlock()
		if effInterval > 0 {
			s.events.signal(true)
		}

		if effInterval <= 0 {
			select {
			case <-ctx.Done():
				return
			case <-s.scheduleCh:
				continue
			case <-time.After(time.Minute):
				continue
			}
		}

		timer := time.NewTimer(time.Duration(effInterval) * time.Minute)
		wokeEarly := false
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-s.scheduleCh:
			timer.Stop()
			wokeEarly = true
		case <-timer.C:
		}

		if wokeEarly || s.getScheduleVer() != ver {
			continue
		}

		s.scanMu.Lock()
		// The timer can fire while a manual scan owns scanMu. Recheck
		// after waiting so a pause or a reschedule wins over the old timer.
		if ctx.Err() != nil || s.getScheduleVer() != ver {
			s.scanMu.Unlock()
			continue
		}
		res, runErr := s.scan(ctx, s.sources, true)
		s.scanMu.Unlock()

		if runErr != nil {
			_ = s.Store.AppendCronLog("ERROR 数据读取或抓取失败")
		} else {
			_ = s.Store.WriteCronStatus(map[string]any{
				"owner":           "go_embedded",
				"last_scan_at":    res["last_scan_at"],
				"fetched_threads": res["fetched_threads"],
				"new_count":       res["new_count"],
				"matched_new":     res["matched_new"],
				"pushed_count":    res["pushed_count"],
				"is_night_mode":   isNight,
				"errors":          res["errors"],
			})
			_ = s.Store.AppendCronLog(fmt.Sprintf(
				"OK fetched=%v new=%v matched=%v pushed=%v",
				res["fetched_threads"], res["new_count"], res["matched_new"], res["pushed_count"],
			))
		}
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	if s.StaticFS == nil {
		writeError(w, http.StatusNotFound, "static assets unavailable")
		return
	}
	data, err := fs.ReadFile(s.StaticFS, "static/index.html")
	if err != nil {
		writeError(w, http.StatusNotFound, "index.html not found")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	if s.StaticFS == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	data, err := fs.ReadFile(s.StaticFS, "static/favicon.svg")
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	snapshot, err := s.Store.LoadDashboard()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	profile, items, recurring, claims := snapshot.Profile, snapshot.Items, snapshot.Recurring, snapshot.Claims

	now := time.Now()
	periodMonth := periodKey(now, "monthly")
	today := periodKey(now, "daily")
	periods := map[string]string{"daily": today, "weekly": periodKey(now, "weekly"), "monthly": periodMonth}
	sanitizeSyncErrors(claims)
	claimsSummary := computeClaimsSummary(claims, periodMonth)

	var activeRec []model.RecurringBenefit
	var claimedThisMonth []model.RecurringBenefit
	claimedValue := 0.0
	totalActiveValue := 0.0
	for _, b := range recurring {
		if b.Status == "active" {
			activeRec = append(activeRec, b)
			totalActiveValue = round2(totalActiveValue + model.Money(b.EstimatedValue))
			pk := periodKey(now, b.Cycle)
			for _, cp := range b.ClaimedPeriods {
				if cp == pk {
					claimedThisMonth = append(claimedThisMonth, b)
					claimedValue = round2(claimedValue + model.Money(b.EstimatedValue))
					break
				}
			}
		}
	}

	matchedCount, maybeCount, filteredCount := 0, 0, 0
	bankCount, vxCount, cashAlipayCount, otherCount := 0, 0, 0, 0
	var unheld []*model.PromoItem
	for i := range items {
		it := &items[i]
		switch it.Verdict {
		case "matched":
			matchedCount++
		case "maybe":
			maybeCount++
		case "filtered":
			filteredCount++
		}
		if it.Verdict == "matched" || it.Verdict == "maybe" {
			switch it.Category {
			case "bank":
				bankCount++
			case "vx":
				vxCount++
			case "cash_alipay":
				cashAlipayCount++
			case "other":
				otherCount++
			}
		}
		if it.Category == "unheld_bank" || it.Verdict == "unheld" {
			unheld = append(unheld, it)
		}
	}

	type unheldAgg struct {
		bank        string
		count       int
		totalAmount float64
		regions     map[string]bool
		tag         string
	}
	aggMap := map[string]*unheldAgg{}
	for _, it := range unheld {
		banks := it.DetectedBanks
		if len(banks) == 0 {
			banks = []string{"其他银行"}
		}
		tag := it.UnheldReasonTag
		if tag == "" {
			tag = "未持卡"
		}
		for _, b := range banks {
			e, ok := aggMap[b]
			if !ok {
				e = &unheldAgg{bank: b, regions: map[string]bool{}, tag: tag}
				aggMap[b] = e
			}
			e.count++
			if it.EstimatedAmount != nil {
				e.totalAmount = round2(e.totalAmount + *it.EstimatedAmount)
			}
			for _, reg := range it.DetectedRegions {
				e.regions[reg] = true
			}
		}
	}

	unheldBankStats := make([]model.UnheldBankStat, 0, len(aggMap))
	for _, v := range aggMap {
		regs := make([]string, 0, len(v.regions))
		for reg := range v.regions {
			regs = append(regs, reg)
		}
		sort.Strings(regs)
		unheldBankStats = append(unheldBankStats, model.UnheldBankStat{
			Bank:        v.bank,
			Count:       v.count,
			TotalAmount: v.totalAmount,
			Regions:     regs,
			Tag:         v.tag,
		})
	}
	sort.Slice(unheldBankStats, func(i, j int) bool {
		if unheldBankStats[i].Count != unheldBankStats[j].Count {
			return unheldBankStats[i].Count > unheldBankStats[j].Count
		}
		return unheldBankStats[i].TotalAmount > unheldBankStats[j].TotalAmount
	})

	s.infoMu.RLock()
	scanInfoOut := s.lastInfo
	s.infoMu.RUnlock()
	if scanInfoOut.Errors == nil {
		scanInfoOut.Errors = []string{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"profile":           maskProfile(profile),
		"today":             today,
		"periods":           periods,
		"read_only":         s.readOnly(r),
		"items":             items,
		"recurring":         recurring,
		"claims":            claims,
		"claims_summary":    claimsSummary,
		"unheld_bank_stats": unheldBankStats,
		"stats": map[string]any{
			"total_items":                len(items),
			"matched_count":              matchedCount,
			"maybe_count":                maybeCount,
			"unheld_bank_count":          len(unheld),
			"filtered_count":             filteredCount,
			"bank_count":                 bankCount,
			"vx_count":                   vxCount,
			"cash_alipay_count":          cashAlipayCount,
			"other_count":                otherCount,
			"active_recurring_count":     len(activeRec),
			"claimed_recurring_count":    len(claimedThisMonth),
			"claimed_value":              claimedValue,
			"total_active_value":         totalActiveValue,
			"current_month":              periodMonth,
			"claims_count":               claimsSummary.TotalCount,
			"claims_month_count":         claimsSummary.MonthCount,
			"claims_month_realized_yuan": claimsSummary.MonthRealizedYuan,
			"claims_month_pending_yuan":  claimsSummary.MonthPendingFaceYuan,
		},
		"scan_info": scanInfoOut,
	})
}

func (s *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Interval *int `json:"interval_minutes"`
	}
	if _, err := decodeOptionalJSON(r, &req); err != nil || req.Interval == nil || *req.Interval < 0 || *req.Interval > 1440 {
		writeError(w, 400, "扫描间隔应为 0 至 1440 分钟")
		return
	}
	interval := *req.Interval
	profile, err := s.Store.LoadProfile()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	profile.ScanIntervalMinutes = interval
	if _, err := s.Store.SaveProfile(profile); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	effInterval, isNight := effectiveIntervalMinutes(profile, time.Now())
	s.infoMu.Lock()
	s.lastInfo.Owner = "go_embedded"
	s.lastInfo.IntervalMinutes = effInterval
	s.lastInfo.IsNightMode = isNight
	if effInterval > 0 {
		nextStr := time.Now().Add(time.Duration(effInterval) * time.Minute).Format("15:04")
		s.lastInfo.NextScanAt = &nextStr
	} else {
		s.lastInfo.NextScanAt = nil
	}
	infoOut := s.lastInfo
	s.infoMu.Unlock()

	s.notifyScheduleChange()
	writeJSON(w, http.StatusOK, map[string]any{
		"scan_info":             infoOut,
		"scan_interval_minutes": interval,
	})
}

func (s *Server) handleIngestText(w http.ResponseWriter, r *http.Request) {
	var payload model.IngestTextRequest
	if hasBody, err := decodeOptionalJSON(r, &payload); !hasBody || err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求")
		return
	}
	if payload.Source == "" {
		payload.Source = "qinfeng"
	}
	if payload.SourceLabel == "" {
		payload.SourceLabel = "清风线报"
	}
	if payload.Author == "" {
		payload.Author = "群主"
	}
	splitMessages := true
	if payload.SplitMessages != nil {
		splitMessages = *payload.SplitMessages
	}

	profile, err := s.Store.LoadProfile()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	existing, err := s.Store.LoadItems()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var blocks []filter.ChatBlock
	if splitMessages {
		blocks = filter.SplitChatPaste(payload.Text)
	} else if trimmed := strings.TrimSpace(payload.Text); trimmed != "" {
		blocks = []filter.ChatBlock{{Sender: payload.Author, Text: trimmed}}
	}
	if len(blocks) == 0 {
		writeError(w, http.StatusBadRequest, "未检测到有效消息内容")
		return
	}

	created := []model.PromoItem{}

	for idx, blk := range blocks {
		firstLine := strings.TrimSpace(strings.SplitN(blk.Text, "\n", 2)[0])
		author := blk.Sender
		if author == "" {
			author = payload.Author
		}
		item := filter.EvaluatePromo(filter.EvalInput{
			Title:       truncRunes(firstLine, 90),
			Body:        blk.Text,
			Profile:     profile,
			Source:      payload.Source,
			SourceLabel: payload.SourceLabel,
			Author:      author,
			PublishedAt: blk.Time,
			ItemID:      fmt.Sprintf("%s_%s_%d", payload.Source, newHexID("", 5), idx),
		})
		created = append(created, filter.EnhanceWithContext(r.Context(), item, profile))
	}

	merged, created, changed := crawler.MergeWithProfile(existing, created, profile)
	skippedDup := len(blocks) - len(created)
	if changed {
		if _, err = s.Store.SaveItems(merged, 0); err != nil {
			writeError(w, 500, "")
			return
		}
	}
	var warnings []string
	if len(created) > 0 && s.NotifyFn(profile.Notify, created) > 0 {
		if err := s.savePushReceipts(created); err != nil {
			warnings = append(warnings, "推送状态保存失败")
		}
	}

	matched, maybe, filtered := 0, 0, 0
	for _, it := range created {
		switch it.Verdict {
		case "matched":
			matched++
		case "maybe":
			maybe++
		case "filtered":
			filtered++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"parsed_blocks": len(blocks),
		"warnings":      warnings,
		"added_count":   len(created),
		"skipped_dup":   skippedDup,
		"matched":       matched,
		"maybe":         maybe,
		"filtered":      filtered,
		"items":         created,
	})
}

func (s *Server) handleIngestInbox(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.EnsureDirs(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	profile, err := s.Store.LoadProfile()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	existing, err := s.Store.LoadItems()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var txtFiles []string
	walkErr := filepath.WalkDir(s.Store.InboxDir, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "_processed" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if ext == ".txt" || ext == ".md" {
			txtFiles = append(txtFiles, path)
		}
		return nil
	})
	if walkErr != nil {
		writeError(w, 500, "")
		return
	}
	sort.Strings(txtFiles)

	if len(txtFiles) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"files_scanned": 0,
			"added_count":   0,
			"message":       "inbox 目录下暂无 .txt 或 .md 文件",
		})
		return
	}

	processedDir := filepath.Join(s.Store.InboxDir, "_processed")
	if err := os.MkdirAll(processedDir, 0o755); err != nil {
		writeError(w, 500, "")
		return
	}

	created := []model.PromoItem{}
	filesScanned := 0
	var processed []string
	for _, fpath := range txtFiles {
		filesScanned++
		raw, rerr := os.ReadFile(fpath)
		if rerr != nil {
			writeError(w, 500, "")
			return
		}
		blocks := filter.SplitChatPaste(string(raw))
		baseName := filepath.Base(fpath)
		for idx, blk := range blocks {
			firstLine := strings.TrimSpace(strings.SplitN(blk.Text, "\n", 2)[0])
			author := blk.Sender
			if author == "" {
				author = "群主"
			}
			item := filter.EvaluatePromo(filter.EvalInput{
				Title:       truncRunes(firstLine, 90),
				Body:        blk.Text,
				Profile:     profile,
				Source:      "qinfeng",
				SourceLabel: "收件箱:" + baseName,
				Author:      author,
				PublishedAt: blk.Time,
				ItemID:      fmt.Sprintf("inbox_%s_%d", newHexID("", 5), idx),
			})
			created = append(created, filter.EnhanceWithContext(r.Context(), item, profile))
		}
		if len(blocks) > 0 {
			processed = append(processed, fpath)
		}
	}
	merged, created, changed := crawler.MergeWithProfile(existing, created, profile)
	if changed {
		if _, err = s.Store.SaveItems(merged, 0); err != nil {
			writeError(w, 500, "")
			return
		}
	}
	for _, path := range processed {
		target := filepath.Join(processedDir, newHexID("done_", 6)+"_"+filepath.Base(path))
		if err := os.Rename(path, target); err != nil {
			writeError(w, 500, "")
			return
		}
	}

	matched, maybe, filtered := 0, 0, 0
	for _, it := range created {
		switch it.Verdict {
		case "matched":
			matched++
		case "maybe":
			maybe++
		case "filtered":
			filtered++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"files_scanned": filesScanned,
		"added_count":   len(created),
		"matched":       matched,
		"maybe":         maybe,
		"filtered":      filtered,
	})
}

func (s *Server) recomputeAllSync(newProfile *model.UserProfile) (map[string]int, error) {
	var profile model.UserProfile
	if newProfile != nil {
		profile = *newProfile
	} else {
		var err error
		profile, err = s.Store.LoadProfile()
		if err != nil {
			return nil, err
		}
	}
	items, err := s.Store.LoadItems()
	if err != nil {
		return nil, err
	}
	updated := make([]model.PromoItem, 0, len(items))
	matched, maybe, filtered := 0, 0, 0
	for _, it := range items {
		newIt := filter.Reevaluate(it, profile)
		switch newIt.Verdict {
		case "matched":
			matched++
		case "maybe":
			maybe++
		case "filtered":
			filtered++
		}
		updated = append(updated, newIt)
	}
	if newProfile != nil {
		err = s.Store.SaveProfileAndItems(profile, updated)
	} else {
		_, err = s.Store.SaveItems(updated, 0)
	}
	if err != nil {
		return nil, err
	}
	return map[string]int{
		"total":    len(updated),
		"matched":  matched,
		"maybe":    maybe,
		"filtered": filtered,
	}, nil
}

func (s *Server) handleRecomputeItems(w http.ResponseWriter, r *http.Request) {
	res, err := s.recomputeAllSync(nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePromoteItem(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("item_id")
	items, err := s.Store.LoadItems()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	targetIdx := -1
	for idx, it := range items {
		if it.ID == itemID {
			targetIdx = idx
			break
		}
	}
	if targetIdx < 0 {
		writeError(w, http.StatusNotFound, "未找到该线报")
		return
	}
	target := items[targetIdx]
	if target.PromotedToRecurring {
		writeError(w, 409, "该线报已加入打卡")
		return
	}

	defDay := 1
	payload := model.PromoteRequest{
		Cycle:              "monthly",
		RefreshDay:         "每月1日",
		ReminderDayOfMonth: &defDay,
	}
	if _, err := decodeOptionalJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求")
		return
	}
	if payload.Cycle == "" {
		payload.Cycle = "monthly"
	}
	if payload.RefreshDay == "" {
		payload.RefreshDay = "每月1日"
	}

	bankOrPlat := "通用"
	if len(target.DetectedBanks) > 0 {
		bankOrPlat = target.DetectedBanks[0]
	} else if len(target.DetectedPlatforms) > 0 {
		bankOrPlat = target.DetectedPlatforms[0]
	}
	region := "全国"
	if len(target.DetectedRegions) > 0 {
		region = strings.Join(target.DetectedRegions, "/")
	}
	tier := "不限"
	if len(target.MatchedCards) > 0 {
		seenT := map[string]bool{}
		var tiers []string
		for _, c := range target.MatchedCards {
			if strings.Contains(c, "·") {
				parts := strings.Split(c, "·")
				t := strings.TrimRight(parts[len(parts)-1], ")")
				if t != "" && !seenT[t] {
					seenT[t] = true
					tiers = append(tiers, t)
				}
			}
		}
		if len(tiers) > 0 {
			tier = strings.Join(tiers, " / ")
		}
	}

	estVal := 0.0
	if payload.EstimatedValue != nil {
		estVal = *payload.EstimatedValue
	} else if target.EstimatedAmount != nil {
		estVal = *target.EstimatedAmount
	}
	claimPath := target.SuggestedPath
	if payload.ClaimPath != nil && *payload.ClaimPath != "" {
		claimPath = *payload.ClaimPath
	} else if claimPath == "" {
		claimPath = truncRunes(target.Body, 120)
	}

	benefit := model.RecurringBenefit{
		ID:                 newHexID("rec_", 5),
		Title:              truncRunes(target.Title, 60),
		BankOrPlatform:     bankOrPlat,
		Region:             region,
		RequiredTier:       tier,
		Cycle:              payload.Cycle,
		RefreshDay:         payload.RefreshDay,
		ReminderDayOfMonth: payload.ReminderDayOfMonth,
		ReminderWeekday:    payload.ReminderWeekday,
		EstimatedValue:     estVal,
		ClaimPath:          claimPath,
		Notes:              payload.Notes,
		Status:             "active",
		LastVerified:       time.Now().Format("2006-01"),
		ClaimedPeriods:     []string{},
		SourceURL:          target.URL,
		SourceItemID:       target.ID,
	}
	benefit.Normalize()
	if !validBenefit(benefit) {
		writeError(w, 400, "请检查活动名称、打卡周期、提醒日与金额")
		return
	}

	recurring, err := s.Store.LoadRecurring()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, old := range recurring {
		if old.ID == benefit.ID {
			writeError(w, 409, "该打卡标识已存在")
			return
		}
	}
	recurring = append([]model.RecurringBenefit{benefit}, recurring...)
	items[targetIdx].PromotedToRecurring = true
	if err := s.Store.SaveRecurringAndItems(recurring, items); err != nil {
		writeError(w, 500, "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"benefit": benefit})
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("item_id")
	items, err := s.Store.LoadItems()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	remaining := make([]model.PromoItem, 0, len(items))
	found := false
	for _, it := range items {
		if it.ID == itemID {
			found = true
			continue
		}
		remaining = append(remaining, it)
	}
	if !found {
		writeError(w, http.StatusNotFound, "未找到该线报")
		return
	}
	if _, err := s.Store.SaveItems(remaining, 0); err != nil {
		writeError(w, 500, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	profile, err := s.Store.LoadProfile()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, maskProfile(profile))
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	prev, err := s.Store.LoadProfile()
	if err != nil {
		writeError(w, 500, "")
		return
	}
	profile := prev
	// Decode a replacement list into fresh elements. Missing fields must never
	// be inherited from a different card at the same array index.
	profile.Cards = nil
	if hasBody, err := decodeOptionalJSON(r, &profile); !hasBody || err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求")
		return
	}
	if profile.Cards == nil {
		profile.Cards = prev.Cards
	}
	profile.Normalize()

	if profile.WealthSync.Password == "" || profile.WealthSync.Password == "********" {
		if prev.WealthSync.Password != "" && (profile.WealthSync.BaseURL != prev.WealthSync.BaseURL || profile.WealthSync.Username != prev.WealthSync.Username) {
			writeError(w, 400, "更换同步服务时请重新填写凭据")
			return
		}
		profile.WealthSync.Password = prev.WealthSync.Password
	}
	if profile.Notify.EndpointOrKey == "" || profile.Notify.EndpointOrKey == "********" {
		if profile.Notify.Enabled && prev.Notify.EndpointOrKey != "" && profile.Notify.Channel != prev.Notify.Channel {
			writeError(w, 400, "更换通道时请重新填写推送配置")
			return
		}
		profile.Notify.EndpointOrKey = prev.Notify.EndpointOrKey
	}
	if profile.LLM.APIKey == "" || profile.LLM.APIKey == "********" {
		if prev.LLM.APIKey != "" && profile.LLM.BaseURL != prev.LLM.BaseURL {
			writeError(w, 400, "更换模型服务时请重新填写凭据")
			return
		}
		profile.LLM.APIKey = prev.LLM.APIKey
	}
	if !validMoney(profile.MinAmount) || !validMoney(profile.Notify.MinPushAmount) || profile.ScanIntervalMinutes < 0 || profile.ScanIntervalMinutes > 1440 {
		writeError(w, 400, "请检查金额与扫描间隔")
		return
	}
	recompute, err := s.recomputeAllSync(&profile)
	if err != nil {
		writeError(w, 500, "")
		return
	}
	s.notifyScheduleChange()
	writeJSON(w, http.StatusOK, map[string]any{
		"profile":   maskProfile(profile),
		"recompute": recompute,
	})
}

func (s *Server) handleListRecurring(w http.ResponseWriter, r *http.Request) {
	recurring, err := s.Store.LoadRecurring()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, recurring)
}

func (s *Server) handleCreateRecurring(w http.ResponseWriter, r *http.Request) {
	var benefit model.RecurringBenefit
	if hasBody, err := decodeOptionalJSON(r, &benefit); !hasBody || err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求")
		return
	}
	benefit.SourceItemID = "" // Only promotion creates a link to a feed item.
	benefit.Normalize()
	if !validBenefit(benefit) {
		writeError(w, 400, "请检查活动名称、打卡周期、提醒日与金额")
		return
	}
	if benefit.ID == "" {
		benefit.ID = newHexID("rec_", 5)
	}
	if strings.ContainsAny(benefit.ID, "/\\") {
		writeError(w, 400, "无效的打卡标识")
		return
	}
	if benefit.LastVerified == "" {
		benefit.LastVerified = time.Now().Format("2006-01")
	}
	recurring, err := s.Store.LoadRecurring()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, old := range recurring {
		if old.ID == benefit.ID {
			writeError(w, 409, "该打卡标识已存在")
			return
		}
	}
	recurring = append([]model.RecurringBenefit{benefit}, recurring...)
	if _, err := s.Store.SaveRecurring(recurring); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, benefit)
}

func (s *Server) handleUpdateRecurring(w http.ResponseWriter, r *http.Request) {
	benefitID := r.PathValue("benefit_id")
	var updated model.RecurringBenefit
	if hasBody, err := decodeOptionalJSON(r, &updated); !hasBody || err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求")
		return
	}
	updated.Normalize()
	if !validBenefit(updated) {
		writeError(w, 400, "请检查活动名称、打卡周期、提醒日与金额")
		return
	}
	recurring, err := s.Store.LoadRecurring()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for idx, b := range recurring {
		if b.ID == benefitID {
			updated.ID = benefitID
			updated.SourceItemID = b.SourceItemID
			updated.ClaimedPeriods = b.ClaimedPeriods
			updated.LastVerified = b.LastVerified
			recurring[idx] = updated
			if _, err := s.Store.SaveRecurring(recurring); err != nil {
				writeError(w, 500, "")
				return
			}
			writeJSON(w, http.StatusOK, updated)
			return
		}
	}
	writeError(w, http.StatusNotFound, "未找到该台账条目")
}

func (s *Server) handleDeleteRecurring(w http.ResponseWriter, r *http.Request) {
	benefitID := r.PathValue("benefit_id")
	recurring, err := s.Store.LoadRecurring()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	remaining := make([]model.RecurringBenefit, 0, len(recurring))
	var sourceID string
	found := false
	for _, b := range recurring {
		if b.ID == benefitID {
			found = true
			sourceID = b.SourceItemID
			continue
		}
		remaining = append(remaining, b)
	}
	if !found {
		writeError(w, http.StatusNotFound, "未找到该台账条目")
		return
	}
	if sourceID == "" {
		_, err = s.Store.SaveRecurring(remaining)
	} else {
		var items []model.PromoItem
		items, err = s.Store.LoadItems()
		if err == nil {
			for i := range items {
				if items[i].ID == sourceID {
					items[i].PromotedToRecurring = false
					break
				}
			}
			err = s.Store.SaveRecurringAndItems(remaining, items)
		}
	}
	if err != nil {
		writeError(w, 500, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleToggleClaim(w http.ResponseWriter, r *http.Request) {
	benefitID := r.PathValue("benefit_id")
	recurring, err := s.Store.LoadRecurring()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for idx := range recurring {
		b := &recurring[idx]
		if b.ID == benefitID {
			pkey := CurrentPeriodKey(b.Cycle)
			exists := false
			var nextPeriods []string
			for _, p := range b.ClaimedPeriods {
				if p == pkey {
					exists = true
				} else {
					nextPeriods = append(nextPeriods, p)
				}
			}
			var claimed bool
			if exists {
				if nextPeriods == nil {
					nextPeriods = []string{}
				}
				b.ClaimedPeriods = nextPeriods
				claimed = false
			} else {
				b.ClaimedPeriods = append(b.ClaimedPeriods, pkey)
				b.LastVerified = time.Now().Format("2006-01")
				claimed = true
			}
			if _, err := s.Store.SaveRecurring(recurring); err != nil {
				writeError(w, 500, "")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"benefit": *b,
				"claimed": claimed,
				"period":  pkey,
			})
			return
		}
	}
	writeError(w, http.StatusNotFound, "未找到该台账条目")
}

func (s *Server) handleExportICS(w http.ResponseWriter, r *http.Request) {
	recurring, err := s.Store.LoadRecurring()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	icsText := ics.GenerateLocalized(recurring, time.Now(), r.URL.Query().Get("lang"))
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="promo-radar-benefits.ics"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(icsText))
}

func (s *Server) handleNotifyTest(w http.ResponseWriter, r *http.Request) {
	profile, err := s.Store.LoadProfile()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	title, body := "【本机自动推送】测试提醒成功", "你的持卡过滤与推送通道已连通（支持卡农自动盯盘 + 清风线报投喂）。"
	if profile.Notify.Language == "en" {
		title, body = "Promo Radar test notification", "Your notification service is connected."
	}
	res := notify.PushNotification(profile.Notify, title, body)
	writeJSON(w, http.StatusOK, map[string]any{"ok": res["ok"]})
}

func (s *Server) handleListClaims(w http.ResponseWriter, r *http.Request) {
	claims, err := s.Store.LoadClaims()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sanitizeSyncErrors(claims)
	targetMonth := r.URL.Query().Get("month")
	if targetMonth == "" {
		targetMonth = CurrentPeriodKey("monthly")
	}
	if targetMonth != "all" {
		if _, e := time.Parse("2006-01", targetMonth); e != nil {
			writeError(w, 400, "月份格式应为 YYYY-MM")
			return
		}
	}
	filtered := make([]model.ClaimRecord, 0, len(claims))
	if targetMonth == "all" {
		filtered = claims
	} else {
		for _, c := range claims {
			if strings.HasPrefix(c.RecordDate, targetMonth) {
				filtered = append(filtered, c)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"claims":  filtered,
		"summary": computeClaimsSummary(claims, targetMonth),
	})
}

func (s *Server) handleCreateClaim(w http.ResponseWriter, r *http.Request) {
	var payload model.ClaimRecord
	if hasBody, err := decodeOptionalJSON(r, &payload); !hasBody || err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求")
		return
	}
	payload.Normalize()
	if !validClaim(payload) {
		writeError(w, 400, "请检查活动名称、日期、金额与领取状态")
		return
	}
	nowStr := time.Now().Format("2006-01-02 15:04:05")
	if payload.ID == "" {
		payload.ID = newHexID("clm_", 5)
	}
	if payload.RecordDate == "" {
		payload.RecordDate = time.Now().Format("2006-01-02")
	}
	if payload.CreatedAt == "" {
		payload.CreatedAt = nowStr
	}
	payload.WealthSyncStatus = "unsynced"
	payload.WealthSyncError = ""

	claims, err := s.Store.LoadClaims()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if strings.ContainsAny(payload.ID, "/\\") {
		writeError(w, 400, "无效的记录标识")
		return
	}
	for _, old := range claims {
		if old.ID == payload.ID {
			writeError(w, 409, "该记录标识已存在")
			return
		}
	}
	payload.WealthSyncID = nil
	profile, err := s.Store.LoadProfile()
	if err == nil && profile.WealthSync.Enabled && profile.WealthSync.AutoSync {
		res := s.Wealth.SyncClaimCreate(profile.WealthSync, payload)
		applyClaimSyncResult(&payload, res)
	}
	claims = append([]model.ClaimRecord{payload}, claims...)
	if _, err := s.Store.SaveClaims(claims); err != nil {
		writeError(w, 500, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"claim":   payload,
		"summary": computeClaimsSummary(claims, CurrentPeriodKey("monthly")),
	})
}

func (s *Server) handleUpdateClaim(w http.ResponseWriter, r *http.Request) {
	claimID := r.PathValue("claim_id")
	var payload model.ClaimRecord
	if hasBody, err := decodeOptionalJSON(r, &payload); !hasBody || err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求")
		return
	}
	payload.Normalize()
	if !validClaim(payload) {
		writeError(w, 400, "请检查活动名称、日期、金额与领取状态")
		return
	}

	claims, err := s.Store.LoadClaims()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for idx, old := range claims {
		if old.ID == claimID {
			updated := payload
			updated.ID = claimID
			if updated.RecordDate == "" {
				updated.RecordDate = old.RecordDate
			}
			updated.CreatedAt = old.CreatedAt
			updated.WealthSyncID = old.WealthSyncID
			updated.WealthSyncStatus = old.WealthSyncStatus
			updated.WealthSyncError = old.WealthSyncError

			profile, perr := s.Store.LoadProfile()
			if perr == nil && profile.WealthSync.Enabled && profile.WealthSync.AutoSync {
				res := s.Wealth.SyncClaimUpdate(profile.WealthSync, updated)
				applyClaimSyncResult(&updated, res)
			} else if updated.WealthSyncID != nil {
				updated.WealthSyncStatus = "unsynced"
			}

			claims[idx] = updated
			if _, err := s.Store.SaveClaims(claims); err != nil {
				writeError(w, 500, "")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"claim":   publicClaim(updated),
				"summary": computeClaimsSummary(claims, CurrentPeriodKey("monthly")),
			})
			return
		}
	}
	writeError(w, http.StatusNotFound, "未找到该领取记录")
}

func (s *Server) handleSettleClaim(w http.ResponseWriter, r *http.Request) {
	claimID := r.PathValue("claim_id")
	var req model.ClaimSettleRequest
	if _, err := decodeOptionalJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求")
		return
	}

	claims, err := s.Store.LoadClaims()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for idx, old := range claims {
		if old.ID == claimID {
			income := old.FaceValueYuan
			if req.ActualIncomeYuan != nil {
				income = *req.ActualIncomeYuan
			} else if old.ActualIncomeYuan > 0 {
				income = old.ActualIncomeYuan
			}
			if !validMoney(income) {
				writeError(w, 400, "核销金额无效")
				return
			}
			updated := old
			updated.Status = "sold"
			updated.ActualIncomeYuan = model.Money(income)

			profile, perr := s.Store.LoadProfile()
			if perr == nil && profile.WealthSync.Enabled && profile.WealthSync.AutoSync {
				res := s.Wealth.SyncClaimUpdate(profile.WealthSync, updated)
				applyClaimSyncResult(&updated, res)
			} else if updated.WealthSyncID != nil {
				updated.WealthSyncStatus = "unsynced"
			}

			claims[idx] = updated
			if _, err := s.Store.SaveClaims(claims); err != nil {
				writeError(w, 500, "")
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"claim":   publicClaim(updated),
				"summary": computeClaimsSummary(claims, CurrentPeriodKey("monthly")),
			})
			return
		}
	}
	writeError(w, http.StatusNotFound, "未找到该领取记录")
}

func (s *Server) handleDeleteClaim(w http.ResponseWriter, r *http.Request) {
	claimID := r.PathValue("claim_id")
	claims, err := s.Store.LoadClaims()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var target *model.ClaimRecord
	remaining := make([]model.ClaimRecord, 0, len(claims))
	for i := range claims {
		if claims[i].ID == claimID {
			c := claims[i]
			target = &c
			continue
		}
		remaining = append(remaining, claims[i])
	}
	if target == nil {
		writeError(w, http.StatusNotFound, "未找到该领取记录")
		return
	}
	if target.WealthSyncID != nil {
		profile, perr := s.Store.LoadProfile()
		if perr != nil {
			writeError(w, 500, "")
			return
		}
		if profile.WealthSync.Enabled && profile.WealthSync.AutoSync {
			if res := s.Wealth.SyncClaimDelete(profile.WealthSync, *target.WealthSyncID); !res.OK {
				writeError(w, http.StatusConflict, "云端删除失败，本地记录已保留，请稍后重试")
				return
			}
		}
	}
	if _, err := s.Store.SaveClaims(remaining); err != nil {
		writeError(w, 500, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"summary": computeClaimsSummary(remaining, CurrentPeriodKey("monthly")),
	})
}

func (s *Server) handleSyncAllClaims(w http.ResponseWriter, r *http.Request) {
	profile, err := s.Store.LoadProfile()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !profile.WealthSync.Enabled {
		writeError(w, http.StatusBadRequest, "请先在「管理与配置 → 同步资产管理」中启用并保存配置")
		return
	}
	claims, err := s.Store.LoadClaims()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	synced := 0
	failed := 0
	errorsList := []string{}
	for i := range claims {
		c := &claims[i]
		if c.WealthSyncStatus == "synced" {
			continue
		}
		var res wealth.SyncResult
		if c.WealthSyncID != nil && *c.WealthSyncID != 0 {
			res = s.Wealth.SyncClaimUpdate(profile.WealthSync, *c)
		} else {
			res = s.Wealth.SyncClaimCreate(profile.WealthSync, *c)
		}
		applyClaimSyncResult(c, res)
		if res.OK {
			synced++
		} else {
			failed++
			errorsList = append(errorsList, fmt.Sprintf("%s: %s", truncRunes(c.Title, 20), c.WealthSyncError))
		}
	}
	if _, err := s.Store.SaveClaims(claims); err != nil {
		writeError(w, 500, "")
		return
	}
	if len(errorsList) > 5 {
		errorsList = errorsList[:5]
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     failed == 0,
		"synced": synced,
		"failed": failed,
		"errors": errorsList,
	})
}

func (s *Server) handleWealthSyncTest(w http.ResponseWriter, r *http.Request) {
	profile, err := s.Store.LoadProfile()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	saved := profile.WealthSync
	var req model.WealthSyncTestRequest
	hasBody, decErr := decodeOptionalJSON(r, &req)
	if decErr != nil {
		writeError(w, http.StatusBadRequest, "无效的 JSON 请求")
		return
	}

	cfg := saved
	if hasBody {
		baseURL := saved.BaseURL
		if req.BaseURL != nil {
			baseURL = *req.BaseURL
		}
		username := saved.Username
		if req.Username != nil {
			username = *req.Username
		}
		rawPW := saved.Password
		if req.Password != nil {
			rawPW = *req.Password
		}
		effPW := rawPW
		if rawPW == "" || rawPW == "********" {
			if saved.Password != "" && (baseURL != saved.BaseURL || username != saved.Username) {
				writeError(w, 400, "更换同步服务时请重新填写凭据")
				return
			}
			effPW = saved.Password
		}
		cfg = model.WealthSyncConfig{
			Enabled:  true,
			BaseURL:  baseURL,
			Username: username,
			Password: effPW,
			AutoSync: saved.AutoSync,
		}
	}

	res := s.Wealth.TestConnection(cfg)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      res.OK,
		"message": map[bool]string{true: "连接成功", false: "连接失败，请检查配置"}[res.OK],
	})
}

func (s *Server) handleInternalShutdown(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	if s.ShutdownFn != nil {
		go func() {
			time.Sleep(50 * time.Millisecond)
			s.ShutdownFn()
		}()
	}
}
