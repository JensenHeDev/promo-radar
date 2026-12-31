package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"promo-radar/internal/crawler"
	"promo-radar/internal/filter"
	"promo-radar/internal/model"
)

func (s *Server) progress(stage string, running bool) {
	s.infoMu.Lock()
	s.lastInfo.Stage = stage
	s.lastInfo.Running = running
	s.infoMu.Unlock()
	s.events.signal(true)
}

// Source names are registered identifiers. Reconstruct a public category
// without sending a source's free-form diagnostics to dashboards or SSE.
func publicSourceError(name, detail string) string {
	for _, category := range []string{"解析失败", "已超时或取消", "已超时", "无有效条目"} {
		if strings.HasSuffix(detail, " "+category) {
			return name + " " + category
		}
	}
	if i := strings.LastIndex(detail, " HTTP "); i >= 0 {
		code := detail[i+len(" HTTP "):]
		if n, err := strconv.Atoi(code); err == nil && len(code) == 3 && n >= 100 && n <= 599 {
			return fmt.Sprintf("%s HTTP %d", name, n)
		}
	}
	return name + " 请求失败"
}

type batch struct {
	i      int
	result crawler.ScanResult
}

func collect(ctx context.Context, sources []crawler.Source, p model.UserProfile, old []model.PromoItem, progress func(string)) crawler.ScanResult {
	ch := make(chan batch, len(sources))
	for i, source := range sources {
		go func() {
			var res crawler.ScanResult
			defer func() {
				if recover() != nil {
					res = crawler.ScanResult{Errors: []string{source.Name() + " 解析失败"}}
				}
				ch <- batch{i, res}
			}()
			// Allow cooperative sources to return partial results before the hard cutoff.
			sourceCtx, cancel := context.WithTimeout(ctx, 85*time.Second)
			defer cancel()
			res = source.Scan(sourceCtx, p, old)
		}()
	}
	parts := make([]crawler.ScanResult, len(sources))
	done := make([]bool, len(sources))
	// Results commit in registration order regardless of network timing.
loop:
	for n := range sources {
		select {
		case b := <-ch:
			parts[b.i] = b.result
			done[b.i] = true
			progress(fmt.Sprintf("%s 完成 · %d/%d", sources[b.i].Name(), n+1, len(sources)))
		case <-ctx.Done():
			break loop
		}
	}
	out := crawler.ScanResult{Errors: []string{}}
	for i, part := range parts {
		if !done[i] {
			out.Errors = append(out.Errors, sources[i].Name()+" 超时")
			continue
		}
		out.NewItems = append(out.NewItems, part.NewItems...)
		out.FetchedThreads += part.FetchedThreads
		out.DetailFetched += part.DetailFetched
		for _, detail := range part.Errors {
			out.Errors = append(out.Errors, publicSourceError(sources[i].Name(), detail))
		}
	}
	return out
}

// scanMu serializes manual and scheduled runs. No network request holds writeMu.
func (s *Server) scan(ctx context.Context, sources []crawler.Source, quiet bool) (result map[string]any, err error) {
	s.progress("抓取中", true)
	defer func() {
		if err != nil {
			s.infoMu.Lock()
			s.lastInfo.Errors = []string{"抓取或保存失败"}
			s.infoMu.Unlock()
			s.progress("抓取失败", false)
		} else {
			s.progress("抓取完成", false)
		}
	}()
	p, err := s.Store.LoadProfile()
	if err != nil {
		return nil, err
	}
	old, err := s.Store.LoadItems()
	if err != nil {
		return nil, err
	}
	budget, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	res := collect(budget, sources, p, old, func(stage string) { s.progress(stage, true) })
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	s.progress("整理线报", true)
	newItems, err := s.commitScan(res.NewItems, &p)
	if err != nil {
		return nil, err
	}
	count := 0
	if len(newItems) > 0 {
		if quiet {
			count = s.maybeNotify(p, newItems)
		} else {
			count = s.NotifyFn(p.Notify, newItems)
		}
		if count > 0 {
			s.writeMu.Lock()
			err := s.savePushReceipts(newItems)
			s.writeMu.Unlock()
			if err != nil {
				res.Errors = append(res.Errors, "推送状态保存失败")
			}
		}
	}
	now := time.Now().Format(time.DateTime)
	s.infoMu.Lock()
	s.lastInfo.LastScanAt = &now
	s.lastInfo.FetchedThreads = res.FetchedThreads
	s.lastInfo.NewCount = len(newItems)
	s.lastInfo.Errors = res.Errors
	s.infoMu.Unlock()
	counts := map[string]int{}
	for _, it := range newItems {
		counts[it.Verdict]++
	}
	return map[string]any{
		"last_scan_at":    now,
		"fetched_threads": res.FetchedThreads,
		"detail_fetched":  res.DetailFetched,
		"new_count":       len(newItems),
		"matched_new":     counts["matched"],
		"filtered_new":    counts["filtered"],
		"maybe_new":       counts["maybe"],
		"pushed_count":    count,
		"errors":          res.Errors,
	}, nil
}

// savePushReceipts runs under writeMu. A read, delete or promotion may
// have committed while the notification was being sent.
func (s *Server) savePushReceipts(sent []model.PromoItem) error {
	ids := map[string]bool{}
	for _, it := range sent {
		if it.Pushed {
			ids[it.ID] = true
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.Store.LoadItems()
	if err != nil {
		return err
	}
	changed := false
	for i := range rows {
		if ids[rows[i].ID] && !rows[i].Pushed {
			rows[i].Pushed, changed = true, true
		}
	}
	if changed {
		if _, err := s.Store.SaveItems(rows, 0); err != nil {
			return err
		}
		s.events.signal(false)
	}
	return nil
}

func (s *Server) commitScan(rows []model.PromoItem, snapshot *model.UserProfile) ([]model.PromoItem, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	latest, err := s.Store.LoadItems()
	if err != nil {
		return nil, err
	}
	p, err := s.Store.LoadProfile()
	if err != nil {
		return nil, err
	}
	// Keep optional refinements on unchanged rules. If a wallet changed
	// during collection, apply the new rules locally without repeating I/O.
	if p.Device != snapshot.Device || p.MinAmount != snapshot.MinAmount || p.LLM != snapshot.LLM ||
		!slices.Equal(p.Cards, snapshot.Cards) || !slices.Equal(p.LivingRegions, snapshot.LivingRegions) ||
		!slices.Equal(p.BlockedKeywords, snapshot.BlockedKeywords) || !slices.Equal(p.Platforms, snapshot.Platforms) {
		for i := range rows {
			rows[i] = filter.Reevaluate(rows[i], p)
		}
	}
	*snapshot = p
	merged, added, changed := crawler.MergeWithProfile(latest, rows, p)
	if changed {
		if _, err = s.Store.SaveItems(merged, 0); err != nil {
			return nil, err
		}
		s.events.signal(false)
	}
	return added, nil
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	if !s.scanMu.TryLock() {
		writeError(w, 409, "已有抓取任务进行中")
		return
	}
	defer s.scanMu.Unlock()
	name := r.PathValue("source")
	var sources []crawler.Source
	for _, src := range s.sources {
		if name == "all" || name == src.Name() {
			sources = append(sources, src)
		}
	}
	if len(sources) == 0 {
		writeError(w, 404, "来源不存在")
		return
	}
	res, err := s.scan(r.Context(), sources, false)
	if err != nil {
		writeError(w, 500, "")
		return
	}
	s.notifyScheduleChange()
	writeJSON(w, 200, res)
}

func (s *Server) handleEnrich(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("item_id")
	limit := 25
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 60 {
			writeError(w, 400, "补图数量应为 1 至 60")
			return
		}
		limit = n
	}
	if !s.enrichMu.TryLock() {
		writeError(w, 409, "正在补图")
		return
	}
	defer s.enrichMu.Unlock()
	p, err := s.Store.LoadProfile()
	if err != nil {
		writeError(w, 500, "")
		return
	}
	old, err := s.Store.LoadItems()
	if err != nil {
		writeError(w, 500, "")
		return
	}
	candidates := []model.PromoItem{}
	for _, it := range old {
		if id != "" {
			if id == it.ID {
				candidates = append(candidates, it)
				break
			}
			continue
		}
		if (strings.HasPrefix(it.Source, "kanong") || strings.HasPrefix(it.Source, "qf_")) && it.URL != "" && it.Verdict != "filtered" && (len(it.Images) == 0 || it.Body == "" || it.Body == it.Title) {
			candidates = append(candidates, it)
			if len(candidates) >= limit {
				break
			}
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	before := slices.Clone(candidates)
	crawler.EnrichBatch(ctx, candidates, func(ctx context.Context, it model.PromoItem) model.PromoItem { return crawler.Enrich(ctx, it, p) })
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	latest, err := s.Store.LoadItems()
	if err != nil {
		writeError(w, 500, "")
		return
	}
	p, err = s.Store.LoadProfile()
	if err != nil {
		writeError(w, 500, "")
		return
	}
	byID := map[string]*model.PromoItem{}
	for i := range latest {
		byID[latest[i].ID] = &latest[i]
	}
	enriched, images := 0, 0
	for i, next := range candidates {
		if it := byID[next.ID]; it != nil {
			if changed, added := crawler.ApplyEnrichment(it, before[i], next, p); changed {
				enriched++
				images += added
			}
		}
	}
	if enriched > 0 {
		if _, err = s.Store.SaveItems(latest, 0); err != nil {
			writeError(w, 500, "")
			return
		}
		s.events.signal(false)
	}
	if id != "" {
		it := byID[id]
		if it == nil {
			writeError(w, 404, "未找到该线报")
			return
		}
		writeJSON(w, 200, map[string]any{"item": it, "images_count": len(it.Images), "new_images": images, "enriched": enriched > 0})
		return
	}
	writeJSON(w, 200, map[string]int{"checked": len(candidates), "enriched": enriched, "new_images": images})
}
