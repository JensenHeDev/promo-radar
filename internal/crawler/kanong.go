package crawler

import (
	"fmt"

	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"promo-radar/internal/filter"
	"promo-radar/internal/model"
)

const (
	kanongBaseURL = "https://www.51kanong.com/"
	defaultUA     = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// BoardThread represents a parsed thread/post summary from a forum board.
type BoardThread struct {
	TID         string
	Title       string
	URL         string
	Author      string
	PublishedAt string
	Views       int
	Replies     int
}

// ScanResult holds the output of a board crawl.
type ScanResult struct {
	FetchedThreads int
	DetailFetched  int
	NewItems       []model.PromoItem
	Errors         []string
}

type boardDef struct {
	Source string
	Label  string
	URL    string
}

var kanongBoards = []boardDef{
	{"kanong_yh", "卡农·羊毛专区", "https://www.51kanong.com/yh-282-1.htm"},
	{"kanong_jl", "卡农·羊毛交流", "https://www.51kanong.com/yh-169-1.htm"},
}

var kanongSkipImgs = []string{"smiley", "none.gif", "phone.png", "avatar", "static/image/common"}

var (
	kanongTbodyRe    = regexp.MustCompile(`^normalthread_(\d+)$`)
	kanongTSRe       = regexp.MustCompile(`\d{2,4}[-/]\d{1,2}[-/]\d{1,2}|\d{1,2}:\d{2}|前|昨天|今天`)
	kanongPageSuffix = regexp.MustCompile(`-\d+\.htm$`)
	nonDigitsRe      = regexp.MustCompile(`\D+`)
)

func resolveURL(baseStr, ref string) string {
	b, err := url.Parse(baseStr)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}

func safeInt(text string) int {
	digits := nonDigitsRe.ReplaceAllString(text, "")
	if digits == "" {
		return 0
	}
	v, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}
	return v
}

// KanongPageURL returns the URL for a given page number on a 51kanong board.
func KanongPageURL(boardURL string, page int) string {
	return kanongPageSuffix.ReplaceAllString(boardURL, fmt.Sprintf("-%d.htm", page))
}

// ParseBoardHTML parses 51kanong board thread listings.
func ParseBoardHTML(htmlText string) []BoardThread {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlText))
	if err != nil {
		return nil
	}
	var threads []BoardThread
	doc.Find("tbody[id]").Each(func(_ int, tbody *goquery.Selection) {
		idAttr, _ := tbody.Attr("id")
		m := kanongTbodyRe.FindStringSubmatch(idAttr)
		if m == nil {
			return
		}
		tid := m[1]
		titleEl := tbody.Find("a.s.xst").First()
		if titleEl.Length() == 0 {
			return
		}
		title := filter.NormalizeText(titleEl.Text())
		if title == "" {
			return
		}
		href, _ := titleEl.Attr("href")
		href = strings.TrimSpace(href)
		threadURL := fmt.Sprintf("%sforum.php?mod=viewthread&tid=%s", kanongBaseURL, tid)
		if href != "" {
			threadURL = resolveURL(kanongBaseURL, href)
		}

		author := ""
		publishedAt := ""
		infoZ := tbody.Find("div.subject_info div.z").First()
		if infoZ.Length() > 0 {
			spans := infoZ.ChildrenFiltered("span")
			if spans.Length() > 0 {
				author = filter.NormalizeText(spans.First().Text())
			}
			spans.EachWithBreak(func(idx int, sp *goquery.Selection) bool {
				if idx == 0 {
					return true
				}
				cls, _ := sp.Attr("class")
				if strings.Contains(cls, "pipe") || strings.Contains(cls, "bull") {
					return true
				}
				ts := ""
				if inner := sp.Find("span").First(); inner.Length() > 0 {
					ts, _ = inner.Attr("title")
				}
				if ts == "" {
					ts, _ = sp.Attr("title")
				}
				if ts == "" {
					ts = sp.Text()
				}
				if ts != "" && kanongTSRe.MatchString(ts) {
					publishedAt = filter.NormalizeText(ts)
					return false
				}
				return true
			})
		}

		views := 0
		if vEl := tbody.Find("span.view").First(); vEl.Length() > 0 {
			views = safeInt(vEl.Text())
		}
		replies := 0
		rEl := tbody.Find("span.reply a").First()
		if rEl.Length() == 0 {
			rEl = tbody.Find("span.reply").First()
		}
		if rEl.Length() > 0 {
			replies = safeInt(rEl.Text())
		}

		threads = append(threads, BoardThread{
			TID:         tid,
			Title:       title,
			URL:         threadURL,
			Author:      author,
			PublishedAt: publishedAt,
			Views:       views,
			Replies:     replies,
		})
	})
	return threads
}

// ParseDetailHTML parses 51kanong thread detail body and up to 6 images.
func ParseDetailHTML(htmlText string) (string, []string) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlText))
	if err != nil {
		return "", []string{}
	}
	tf := doc.Find("td.t_f").First()
	if tf.Length() == 0 {
		return "", []string{}
	}
	cleanDetail(tf)
	images := []string{}
	seen := map[string]bool{}
	tf.Find("img").Each(func(_ int, img *goquery.Selection) {
		src, _ := img.Attr("zoomfile")
		if strings.TrimSpace(src) == "" {
			src, _ = img.Attr("file")
		}
		if strings.TrimSpace(src) == "" {
			src, _ = img.Attr("data-src")
		}
		if strings.TrimSpace(src) == "" {
			src, _ = img.Attr("src")
		}
		src = strings.TrimSpace(src)
		if src == "" {
			return
		}
		lower := strings.ToLower(src)
		for _, skip := range kanongSkipImgs {
			if strings.Contains(lower, skip) {
				return
			}
		}
		full := resolveURL(kanongBaseURL, src)
		if validWebURL(full) && !seen[full] {
			seen[full] = true
			images = append(images, full)
		}
	})
	if len(images) > 6 {
		images = images[:6]
	}
	return filter.NormalizeText(tf.Text()), images
}
