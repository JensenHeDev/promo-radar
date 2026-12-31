package crawler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"promo-radar/internal/model"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func mockPage(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestPageTimeoutRetainsCollectedHeadlines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const base = "https://mock.invalid/"
		f := forum{name: "fixture", base: base, boards: []boardDef{{"board", "示例", base}}, page: QFPageURL, list: func(string) []BoardThread {
			return []BoardThread{{TID: "2", Title: "招行立减5元", URL: base + "post/2"}}
		}}
		calls := 0
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return mockPage(200, "ok"), nil
			}
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		result := f.scan(ctx, client, model.UserProfile{}, []model.PromoItem{{ID: "board_1", Source: "board"}})
		if calls != 2 || len(result.Errors) == 0 || len(result.NewItems) != 1 || result.NewItems[0].ID != "board_2" {
			t.Fatal("timeout of a later page lost completed work or started further requests")
		}
	})
}

func TestScanMixedPageAndMergedHistory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const base = "https://mock.invalid/"
		f := forum{name: "mock", base: base, boards: []boardDef{{"board", "示例", base}},
			page: QFPageURL, list: func(page string) []BoardThread {
				switch page {
				case "":
					return []BoardThread{{TID: "1", Title: "旧帖"}, {TID: "2", Title: "新帖"}, {TID: "2", Title: "重复"}}
				case "2":
					return []BoardThread{{TID: "3", Title: "第二页"}, {TID: "4", Title: "旧帖"}}
				default:
					return nil
				}
			}}
		cli := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return mockPage(200, r.URL.Query().Get("page")), nil
		})}
		old := []model.PromoItem{{ID: "board_1", Source: "board"}, {ID: "board_4", Source: "board"}}
		result := f.scan(t.Context(), cli, model.UserProfile{}, old)
		if len(result.NewItems) != 2 || result.NewItems[1].ID != "board_3" {
			t.Error("duplicate or pinned post stopped pagination")
		}

		a, b := testOffer("primary"), testOffer("board_2")
		b.Source, b.TID, b.SourceLabel = "board", "2", "乙"
		rows, _, _ := Merge([]model.PromoItem{a}, []model.PromoItem{b})
		b.FetchedAt = "2027-01-01 00:00:01"
		if _, added, _ := Merge(rows, []model.PromoItem{b}); len(added) != 0 {
			t.Error("merged thread reappeared on the following day")
		}
		result = f.scan(t.Context(), cli, model.UserProfile{}, append(old, rows...))
		if len(result.NewItems) != 0 {
			t.Error("merged thread fetched again")
		}
	})
}

func TestFetchRetryPolicy(t *testing.T) {
	for _, tc := range []struct {
		name       string
		code       int
		retryAfter string
		attempts   int
		elapsed    time.Duration
	}{
		{"transient", 503, "", 3, 300 * time.Millisecond},
		{"requestTimeout", 408, "", 3, 300 * time.Millisecond},
		{"rateLimited", 429, "1", 3, 2 * time.Second},
		{"excessiveDelay", 429, "60", 1, 0},
		{"permanent", 404, "", 1, 0},
		{"success", 200, "", 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				cli := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					if r.Method != "GET" || r.Header.Get("User-Agent") == "" {
						t.Error("missing request metadata")
					}
					if calls == 3 || tc.code == 200 {
						return mockPage(200, "ok"), nil
					}
					p := mockPage(tc.code, "ignored")
					p.Header.Set("Retry-After", tc.retryAfter)
					return p, nil
				})}
				start := time.Now()
				code, body, err := fetch(t.Context(), cli, "https://mock.invalid/", 2, 100*time.Millisecond)
				if err != nil || calls != tc.attempts || time.Since(start) != tc.elapsed {
					t.Fatal("unexpected retry count or delay")
				}
				if tc.attempts == 3 || tc.code == 200 {
					if code != 200 || body != "ok" {
						t.Error("successful response lost")
					}
				} else if code != tc.code || body != "" {
					t.Error("error response body exposed")
				}
			})
		})
	}
}

func TestFetchTimeoutAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name            string
		attempts        int
		budget, elapsed time.Duration
		want            error
	}{
		{"perAttemptTimeout", 3, 10 * time.Second, 3300 * time.Millisecond, errRequest},
		{"duringRequest", 1, 500 * time.Millisecond, 500 * time.Millisecond, context.DeadlineExceeded},
		{"duringBackoff", 1, 1050 * time.Millisecond, 1050 * time.Millisecond, context.DeadlineExceeded},
		{"lastRequest", 3, 3 * time.Second, 3 * time.Second, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				calls := 0
				cli := &http.Client{Timeout: time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					<-r.Context().Done()
					return nil, r.Context().Err()
				})}
				ctx, cancel := context.WithTimeout(t.Context(), tc.budget)
				defer cancel()
				status, body, err := fetch(ctx, cli, "https://mock.invalid/", 2, 100*time.Millisecond)
				if !errors.Is(err, tc.want) || status != 0 || body != "" || calls != tc.attempts || time.Since(start) != tc.elapsed {
					t.Fatalf("unexpected timeout result after %d attempts", calls)
				}
			})
		})
	}
}

func TestFetchLimitsAndErrorSanitization(t *testing.T) {
	for _, tc := range []struct {
		name  string
		size  int
		want  error
		calls int
	}{{"atLimit", maxHTML, nil, 1}, {"tooLarge", maxHTML + 1, errLarge, 1}, {"transport", 0, errRequest, 3}} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			cli := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				calls++
				if tc.size == 0 {
					return nil, errors.New("mock failure detail")
				}
				return mockPage(200, strings.Repeat("x", tc.size)), nil
			})}
			code, body, err := fetch(t.Context(), cli, "https://mock.invalid/", 2, 0)
			if err != tc.want || calls != tc.calls {
				t.Fatal("unexpected error or request count")
			}
			if err != nil && body != "" || err == nil && (code != 200 || len(body) != maxHTML) {
				t.Fatal("response boundary not enforced")
			}
		})
	}
}

func TestEnrichUsesOnlySourceAndKeepsExistingImages(t *testing.T) {
	f := forum{base: "https://mock.invalid/", detail: ParseQFDetailHTML}
	calls := 0
	cli := siteClient(f.base)
	cli.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path == "/redirect" {
			res := mockPage(302, "")
			res.Header.Set("Location", "https://elsewhere.invalid/")
			return res, nil
		}
		return mockPage(200, `<article>明天截止<img src="https://img.invalid/a"><img src="https://img.invalid/b"></article>`), nil
	})
	it := model.PromoItem{ID: "old", Read: true, Title: "工行领5元", FetchedAt: "2026-07-01T10:00:00+08:00", Images: []string{"https://img.invalid/old", "https://img.invalid/a"}}
	for _, target := range []string{"https://elsewhere.invalid/", "http://mock.invalid/", "https://mock.invalid/redirect"} {
		it.URL = target
		got := f.enrich(t.Context(), cli, it, model.UserProfile{})
		if got.Body != "" || !slices.Equal(got.Images, it.Images) {
			t.Error("disallowed request changed item")
		}
	}
	if calls != 1 {
		t.Fatal("unexpected request outside the source")
	}
	it.URL = f.base + "detail"
	got := f.enrich(t.Context(), cli, it, model.UserProfile{})
	if calls != 2 || got.ID != it.ID || !got.Read || got.Body != "明天截止" || got.ExpiresAt != "2026-07-02T23:59:59+08:00" {
		t.Error("detail enrichment lost user state or time anchor")
	}
	if !slices.Equal(got.Images, []string{"https://img.invalid/old", "https://img.invalid/a", "https://img.invalid/b"}) {
		t.Error("detail fetch lost or duplicated images")
	}
}

// Two sources share a parent but have separate request budgets and retry state.
// Both clients are entirely in memory, including redirects and detail requests.
func TestForumSourceIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const base = "https://mock.invalid/"
		f := forum{name: "mock", base: base, boards: []boardDef{{"board", "示例", base}},
			page: QFPageURL, list: func(string) []BoardThread {
				return []BoardThread{{TID: "1", Title: "工行领5元", URL: base + "details"}}
			}, detail: ParseQFDetailHTML}
		var attempts atomic.Int32
		slow := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}
		fast := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if attempts.Add(1) == 1 {
				return mockPage(503, "ignored"), nil
			}
			if r.URL.Path == "/details" {
				return mockPage(200, "<article>领券路径</article>"), nil
			}
			return mockPage(200, "list"), nil
		})}
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		defer cancel()
		done := make(chan ScanResult, 1)
		go func() { done <- f.scan(ctx, slow, model.UserProfile{}, nil) }()
		result := f.scan(t.Context(), fast, model.UserProfile{}, nil)
		failed := <-done
		if len(failed.NewItems) != 0 || len(failed.Errors) == 0 || t.Context().Err() != nil {
			t.Fatal("source timeout not contained")
		}
		if len(result.Errors) != 0 || len(result.NewItems) != 1 || result.DetailFetched != 1 || attempts.Load() != 3 {
			t.Fatal("healthy source did not recover independently")
		}
		if it := result.NewItems[0]; it.ID != "board_1" || it.SourceLabel != "示例" || it.Body != "领券路径" {
			t.Error("source identity or details lost")
		}
	})
}
