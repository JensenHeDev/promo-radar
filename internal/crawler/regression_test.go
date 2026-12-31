package crawler

import (
	"context"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"promo-radar/internal/model"
)

func TestBoardListingsKeepOnlyUsablePosts(t *testing.T) {
	const html = `<table>
        <tbody id="stickthread_1"><tr><td><a class="s xst">置顶</a></td></tr></tbody>
        <tbody id="normalthread_2"><tr><td><a class="s xst"> </a></td></tr></tbody>
        <tbody id="normalthread_3"><tr><td><a class="s xst" href="/thread-3">工行  领５元</a>
          <div class="subject_info"><div class="z"><span>示例</span><span class="pipe">|</span><span><span title="2026-12-30 18:20">刚刚</span></span></div></div>
          <span class="view">1,234</span><span class="reply"><a>56</a></span>
        </td></tr></tbody>
    </table>`
	got := ParseBoardHTML(html)
	want := BoardThread{TID: "3", Title: "工行 领5元", URL: kanongBaseURL + "thread-3", Author: "示例", PublishedAt: "2026-12-30 18:20", Views: 1234, Replies: 56}
	if len(got) != 1 || got[0] != want {
		t.Error("invalid thread or lost board metadata")
	}

	// A thumbnail with no title must not consume the ID of the real entry.
	list := ParseQFListHTML(`<li class="article-list"><a href="/post/4"></a></li><li class="article-list"><a href="/post/4">工行领5元</a></li>`)
	hot := ParseQFHotHTML(`<ul class="hot-list" data-range="today"><li><a class="hot-link" href="/post/4"></a></li><li><a class="hot-link" href="/post/4">工行领5元</a></li></ul>`)
	for _, rows := range [][]BoardThread{list, hot} {
		if len(rows) != 1 || rows[0].TID != "4" || rows[0].Title != "工行领5元" {
			t.Error("empty entry suppressed valid post")
		}
	}
}

func TestDetailCleanup(t *testing.T) {
	const inner = `开头<p>领&nbsp;取<br>满２０元减５元</p><div>结束</div>
    <script>脚本</script><style>样式</style><noscript>替代内容</noscript>
    <iframe>内嵌</iframe><div class="signature">签名</div><aside class="ad">广告<img src="/ad.jpg"></aside>
    <div class="quote"><blockquote>旧帖<img src="/old.jpg"></blockquote></div>
    <template>模板</template><span hidden>隐藏</span><img src="data:image/png,xx">
    <img src="/avatar.png"><img src="javascript:void(0)"><img data-src="/one.jpg" src="/placeholder.png">
    <img src="/one.jpg"><img src="//img.invalid/two.jpg">`
	for _, tc := range []struct {
		name, html, base, second string
		parse                    func(string) (string, []string)
	}{
		{"kanong", `<table><tr><td class="t_f">` + inner + `<img zoomfile="/original.jpg" file="/small.jpg"></td><td class="t_f">回复</td></tr></table>`, kanongBaseURL, "https://img.invalid/two.jpg", ParseDetailHTML},
		{"qingfeng", `<article>侧栏<div class="post-content">` + inner + `<img src="/original.jpg"></div></article>`, qfBaseURL, "http://img.invalid/two.jpg", ParseQFDetailHTML},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, images := tc.parse(tc.html)
			if body != "开头 领 取 满20元减5元 结束" {
				t.Error("unrelated text retained or adjacent blocks joined")
			}
			if !slices.Equal(images, []string{tc.base + "one.jpg", tc.second, tc.base + "original.jpg"}) {
				t.Error("image filtering, resolution or ordering failed")
			}
			if body, images := tc.parse("<nav>outside</nav>"); body != "" || len(images) > 0 {
				t.Error("unexpected fallback to whole page")
			}
		})
	}
	_, images := ParseQFDetailHTML(`<article><img src="/1"><img src="/2"><img src="/3"><img src="/4"><img src="/5"><img src="/6"><img src="/7"></article>`)
	if len(images) != 6 || images[5] != qfBaseURL+"6" {
		t.Fatal("image limit")
	}
}

func TestEnrichBatchBoundedAndCancelable(t *testing.T) {
	for _, stop := range []bool{false, true} {
		t.Run(strconv.FormatBool(stop), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				items := make([]model.PromoItem, 19)
				for i := range items {
					items[i].ID = strconv.Itoa(i)
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				var calls atomic.Int32
				release, done := make(chan struct{}), make(chan struct{})
				go func() {
					defer close(done)
					EnrichBatch(ctx, items, func(ctx context.Context, it model.PromoItem) model.PromoItem {
						calls.Add(1)
						select {
						case <-release:
							it.Images = []string{it.ID}
						case <-ctx.Done():
						}
						return it
					})
				}()
				synctest.Wait()
				if calls.Load() != 4 {
					t.Error("expected four blocked workers")
				}
				if stop {
					cancel()
				} else {
					close(release)
				}
				<-done
				if stop {
					if calls.Load() != 4 {
						t.Error("cancellation scheduled extra requests")
					}
					return
				}
				if int(calls.Load()) != len(items) {
					t.Error("slot processed more than once")
				}
				for i, it := range items {
					if !slices.Equal(it.Images, []string{strconv.Itoa(i)}) {
						t.Error("result assigned to wrong slot")
						break
					}
				}
			})
		})
	}
}

func testOffer(id string) model.PromoItem {
	amount := 5.0
	return model.PromoItem{ID: id, Source: "first", SourceLabel: "甲", Title: "工商银行周末到店消费满50减5元",
		FetchedAt: "2026-12-30 11:20:00", DetectedBanks: []string{"工商银行"}, DetectedRegions: []string{"广州"}, EstimatedAmount: &amount}
}

func TestMergeStableIdentityAndEnrichment(t *testing.T) {
	old, other := testOffer("history"), testOffer("other")
	old.Read, old.PromotedToRecurring, old.Pushed = true, true, true
	old.Images = []string{"one"}
	news := testOffer("new")
	news.Source, news.SourceLabel, news.Title = "second", "乙", "转发！工行周末到店消费满50减5元"
	news.Images = []string{"one", "two"}
	news.AlsoSeen = []string{"丙", "甲"}
	news.Body, news.SuggestedPath = "活动详情", "首页领券"
	same := news
	same.Images = []string{"three"}
	rows, added, changed := Merge([]model.PromoItem{old, other}, []model.PromoItem{news, same})
	if !changed || len(rows) != 2 || len(added) != 0 || rows[0].ID != "history" || rows[1].ID != "other" {
		t.Fatal("existing IDs or order changed")
	}
	got := rows[0]
	if !got.Read || !got.PromotedToRecurring || !got.Pushed || got.SuggestedPath != news.SuggestedPath || got.Body != news.Body {
		t.Error("lost local state or details")
	}
	if !slices.Equal(got.AlsoSeen, []string{"乙", "丙"}) || !slices.Equal(got.Images, []string{"one", "two", "three"}) {
		t.Error("missing source or duplicate-ID enrichment")
	}
	if _, again, changed := Merge(rows, []model.PromoItem{news, same}); changed || len(again) != 0 {
		t.Error("replayed scan was not idempotent")
	}
	rows, added, changed = Merge(nil, []model.PromoItem{old, news})
	if !changed || len(rows) != 1 || len(added) != 1 || len(added[0].Images) != 2 {
		t.Error("new batch deduplication")
	}
}

func TestEnrichmentPreservesConcurrentDetails(t *testing.T) {
	before := testOffer("a")
	latest := before
	latest.Read = true
	latest.Body = "新正文"
	latest.Images = []string{"from-scan"}
	if changed, _ := ApplyEnrichment(&latest, before, before, model.UserProfile{}); changed || latest.Body != "新正文" {
		t.Fatal("unsuccessful fetch erased a concurrent change")
	}
	next := before
	next.Body = "另一个版本"
	next.Images = []string{"from-detail", "from-scan"}
	changed, added := ApplyEnrichment(&latest, before, next, model.UserProfile{})
	if !changed || added != 1 || !latest.Read || latest.Body != "新正文" || !slices.Equal(latest.Images, []string{"from-scan", "from-detail"}) {
		t.Fatal("concurrent enrichment lost data")
	}
}

func TestMergedBodyRechecksEligibility(t *testing.T) {
	primary := testOffer("a")
	primary.Read = true
	primary.Verdict = "matched"
	other := testOffer("b")
	other.Source = "second"
	other.Body = "仅限信用卡"
	rows, added, changed := MergeWithProfile([]model.PromoItem{primary}, []model.PromoItem{other}, model.UserProfile{Cards: []model.CardAccount{{Bank: "工行", Region: "广州", Tier: "二类"}}})
	if !changed || len(added) != 0 || !rows[0].Read || rows[0].Verdict != "maybe" || len(rows[0].MatchedCards) != 0 {
		t.Fatal("merged details did not apply the card restriction")
	}
}

func TestMergeSameHeadlineDifferentTerms(t *testing.T) {
	a, b := testOffer("a"), testOffer("b")
	a.Title, b.Title = "工行周末到店消费优惠", "工行周末到店消费优惠"
	b.Source = "second"
	for _, bodies := range [][2]string{{"到店满100减5", "到店满50减5"}, {"限新户领取", "限老户领取"}, {"限信用卡", "限借记卡"}} {
		a.Body, b.Body = bodies[0], bodies[1]
		if rows, _, _ := Merge(nil, []model.PromoItem{a, b}); len(rows) != 2 {
			t.Error("conflicting offer terms hidden by identical headlines")
		}
	}
}

func TestMergeSeparateCampaigns(t *testing.T) {
	original := testOffer("old")
	for name, change := range map[string]func(*model.PromoItem){
		"day":          func(v *model.PromoItem) { v.FetchedAt = "2026-12-31 09:00:00" },
		"expiry":       func(v *model.PromoItem) { v.ExpiresAt = "2026-12-30T12:00:00+08:00" },
		"region":       func(v *model.PromoItem) { v.DetectedRegions = []string{"深圳"} },
		"bank":         func(v *model.PromoItem) { v.DetectedBanks = []string{"建设银行"} },
		"amount":       func(v *model.PromoItem) { value := 4.0; v.EstimatedAmount = &value },
		"threshold":    func(v *model.PromoItem) { v.Title = "工行周末到店消费满80减5元" },
		"newCustomers": func(v *model.PromoItem) { v.Title += "限新户" },
		"cardType":     func(v *model.PromoItem) { v.Title = "信用卡" + v.Title },
	} {
		t.Run(name, func(t *testing.T) {
			v := testOffer("new")
			v.Source = "second"
			change(&v)
			rows, added, changed := Merge([]model.PromoItem{original}, []model.PromoItem{v})
			if !changed || len(added) != 1 || len(rows) != 2 || rows[0].ID != "new" {
				t.Error("distinct campaign merged")
			}
		})
	}
}
