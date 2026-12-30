package crawler

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"promo-radar/internal/filter"
	"promo-radar/internal/model"
)

// Source consumes a read-only snapshot. Only the server merges and persists results.
type Source interface {
	Name() string
	Scan(context.Context, model.UserProfile, []model.PromoItem) ScanResult
}

type forum struct {
	name, base, prefix string
	boards             []boardDef
	page               func(string, int) string
	list               func(string) []BoardThread
	hot                func(string) []BoardThread
	detail             func(string) (string, []string)
}

var forums = []forum{
	{"kanong", kanongBaseURL, "kanong", kanongBoards, KanongPageURL, ParseBoardHTML, nil, ParseDetailHTML},
	{"qinfeng", qfBaseURL, "qf_", qinfengBoards, QFPageURL, ParseQFListHTML, ParseQFHotHTML, ParseQFDetailHTML},
}

func Sources() []Source      { return []Source{forums[0], forums[1]} }
func (f forum) Name() string { return f.name }

func (f forum) Scan(ctx context.Context, p model.UserProfile, history []model.PromoItem) ScanResult {
	return f.scan(ctx, siteClient(f.base), p, history)
}

func (f forum) scan(ctx context.Context, cli *http.Client, p model.UserProfile, history []model.PromoItem) ScanResult {
	result := ScanResult{Errors: []string{}, NewItems: []model.PromoItem{}}
	known := make(map[string]bool, len(history))
	active := map[string]bool{}
	for _, it := range history {
		known[it.ID] = true
		active[it.Source] = true
	}
	remaining := 40
	boards := append([]boardDef{}, f.boards...)
	if f.hot != nil {
		boards = append(boards, boardDef{"qf_hot", "清风·热门榜", f.base})
	}
	for _, b := range boards {
		var threads []BoardThread
		hot := b.Source == "qf_hot"
		for page := 1; page <= 4 && ctx.Err() == nil; page++ {
			target := f.page(b.URL, page)
			if hot {
				target = b.URL
			}
			status, doc, err := fetch(ctx, cli, target, 2, 450*time.Millisecond)
			if err != nil {
				result.Errors = append(result.Errors, b.Label+" 请求失败")
				break
			}
			if status != http.StatusOK {
				result.Errors = append(result.Errors, fmt.Sprintf("%s HTTP %d", b.Label, status))
				break
			}
			var posts []BoardThread
			if hot {
				posts = f.hot(doc)
				posts = posts[:min(15, len(posts))]
			} else {
				posts = f.list(doc)
			}
			if len(posts) == 0 {
				if page == 1 {
					result.Errors = append(result.Errors, b.Label+" 无有效条目")
				}
				break
			}
			result.FetchedThreads += len(posts)
			hit := false
			for _, post := range posts {
				id := b.Source + "_" + post.TID
				if known[id] {
					hit = true
					continue
				}
				known[id] = true
				threads = append(threads, post)
			}
			if hot || hit || !active[b.Source] {
				break
			}
			if wait(ctx, 350*time.Millisecond) != nil {
				break
			}
		}
		for _, post := range threads {
			if ctx.Err() != nil {
				break
			}
			input := filter.EvalInput{Title: post.Title, Profile: p, Source: b.Source, SourceLabel: b.Label, TID: post.TID,
				URL: post.URL, Author: post.Author, PublishedAt: post.PublishedAt, Views: post.Views, Replies: post.Replies}
			if input.Author == "" && f.name == "qinfeng" {
				input.Author = "清风汇总"
			}
			it := filter.EvaluatePromo(input)
			if remaining > 0 && sameSite(f.base, post.URL) && (it.Verdict != "filtered" || utf8.RuneCountInString(it.Title) <= 6) {
				remaining--
				if wait(ctx, 180*time.Millisecond) != nil {
					break
				}
				if body, images, ok := f.details(ctx, cli, post.URL); ok {
					input.Body, input.Images = body, images
					it = filter.EvaluatePromo(input)
					result.DetailFetched++
				}
			}
			result.NewItems = append(result.NewItems, filter.EnhanceWithContext(ctx, it, p))
		}
		if ctx.Err() != nil {
			result.Errors = append(result.Errors, f.name+" 已超时或取消")
			break
		}
	}
	return result
}
func (f forum) details(ctx context.Context, cli *http.Client, target string) (string, []string, bool) {
	if !sameSite(f.base, target) {
		return "", nil, false
	}
	status, doc, err := fetch(ctx, cli, target, 1, 500*time.Millisecond)
	if err != nil || status != 200 {
		return "", nil, false
	}
	body, images := f.detail(doc)
	return body, images, body != "" || len(images) > 0
}

func Enrich(ctx context.Context, it model.PromoItem, p model.UserProfile) model.PromoItem {
	for _, f := range forums {
		if !strings.HasPrefix(it.Source, f.prefix) {
			continue
		}
		return f.enrich(ctx, siteClient(f.base), it, p)
	}
	return it
}

func (f forum) enrich(ctx context.Context, cli *http.Client, it model.PromoItem, p model.UserProfile) model.PromoItem {
	body, images, ok := f.details(ctx, cli, it.URL)
	if !ok {
		return it
	}
	if body != "" {
		it.Body = body
	}
	it.Images = appendImages(it.Images, images)
	return filter.Reevaluate(it, p)
}

// Each worker owns its result slot. Cancellation stops scheduling new requests.
func EnrichBatch(ctx context.Context, items []model.PromoItem, update func(context.Context, model.PromoItem) model.PromoItem) {
	jobs := make(chan int)
	var workers sync.WaitGroup
	for range min(4, len(items)) {
		workers.Go(func() {
			for i := range jobs {
				if ctx.Err() == nil {
					items[i] = update(ctx, items[i])
				}
			}
		})
	}
	for i := range items {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	workers.Wait()
}
