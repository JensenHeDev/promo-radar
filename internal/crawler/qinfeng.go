package crawler

import (
	"fmt"

	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"promo-radar/internal/filter"
)

const qfBaseURL = "http://v.qfxbw.com/"

var qinfengBoards = []boardDef{
	{"qf_zuankeba", "清风·赚客吧", "http://v.qfxbw.com/category/zuankeba"},
	{"qf_xinzuanba", "清风·新赚吧", "http://v.qfxbw.com/category/xinzuanba"},
	{"qf_qingfeng", "清风·精选", "http://v.qfxbw.com/category/qingfeng"},
	{"qf_xiaodigu", "清风·小嘀咕", "http://v.qfxbw.com/category/xiaodigu"},
	{"qf_weibo", "清风·微博", "http://v.qfxbw.com/category/weibo"},
}

var qfSkipImgs = []string{"q.qlogo.cn", "promo-banner", "avatar", "smiley", "none.gif"}

var (
	qfPostIDRe = regexp.MustCompile(`/post/(\d+)`)
	qfTimeRe   = regexp.MustCompile(`(\d{2}-\d{2}|\d{1,2}:\d{2})\s*$`)
)

// QFPageURL returns the URL for a given page number on a qfxbw board.
func QFPageURL(boardURL string, page int) string {
	if page == 1 {
		return boardURL
	}
	return fmt.Sprintf("%s?page=%d", boardURL, page)
}

// ParseQFListHTML parses v.qfxbw.com category list HTML.
func ParseQFListHTML(htmlText string) []BoardThread {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlText))
	if err != nil {
		return nil
	}
	var posts []BoardThread
	seenIDs := map[string]bool{}

	doc.Find("li.article-list").Each(func(_ int, li *goquery.Selection) {
		if li.HasClass("top") {
			return
		}
		a := li.Find(`a[href*="/post/"]`).First()
		if a.Length() == 0 {
			return
		}
		href, _ := a.Attr("href")
		href = strings.TrimSpace(href)
		m := qfPostIDRe.FindStringSubmatch(href)
		if m == nil {
			return
		}
		postID := m[1]
		if seenIDs[postID] {
			return
		}

		title := filter.NormalizeText(a.Text())
		if title == "" {
			return
		}
		seenIDs[postID] = true
		publishedAt := ""
		fullText := filter.NormalizeText(li.Text())
		if tm := qfTimeRe.FindStringSubmatch(fullText); tm != nil {
			publishedAt = tm[1]
		}
		posts = append(posts, BoardThread{
			TID:         postID,
			Title:       title,
			URL:         resolveURL(qfBaseURL, href),
			PublishedAt: publishedAt,
		})
	})
	return posts
}

// ParseQFHotHTML parses today/month hot posts from v.qfxbw.com home page.
func ParseQFHotHTML(htmlText string) []BoardThread {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlText))
	if err != nil {
		return nil
	}
	var posts []BoardThread
	seenIDs := map[string]bool{}

	for _, rangeName := range []string{"today", "month"} {
		ul := doc.Find(fmt.Sprintf(`ul.hot-list[data-range="%s"]`, rangeName)).First()
		if ul.Length() == 0 {
			continue
		}
		pubLabel := "今日热榜"
		if rangeName == "month" {
			pubLabel = "本月热榜"
		}
		ul.Find(`a.hot-link[href*="/post/"]`).Each(func(_ int, a *goquery.Selection) {
			href, _ := a.Attr("href")
			href = strings.TrimSpace(href)
			m := qfPostIDRe.FindStringSubmatch(href)
			if m == nil {
				return
			}
			postID := m[1]
			if seenIDs[postID] {
				return
			}

			titleAttr, _ := a.Attr("title")
			title := filter.NormalizeText(titleAttr)
			if title == "" {
				title = filter.NormalizeText(a.Text())
			}
			if title == "" {
				return
			}
			seenIDs[postID] = true
			posts = append(posts, BoardThread{
				TID:         postID,
				Title:       title,
				URL:         resolveURL(qfBaseURL, href),
				PublishedAt: pubLabel,
			})
		})
	}
	return posts
}

// ParseQFDetailHTML parses v.qfxbw.com post detail content and up to 6 images.
func ParseQFDetailHTML(htmlText string) (string, []string) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlText))
	if err != nil {
		return "", []string{}
	}
	container := doc.Find(".post-content").First()
	if container.Length() == 0 {
		container = doc.Find("article").First()
	}
	if container.Length() == 0 {
		return "", []string{}
	}

	cleanDetail(container)
	images := []string{}
	seen := map[string]bool{}
	container.Find("img").Each(func(_ int, img *goquery.Selection) {
		src, _ := img.Attr("data-src")
		if strings.TrimSpace(src) == "" {
			src, _ = img.Attr("src")
		}
		src = strings.TrimSpace(src)
		if src == "" {
			return
		}
		lower := strings.ToLower(src)
		for _, skip := range qfSkipImgs {
			if strings.Contains(lower, skip) {
				return
			}
		}
		full := resolveURL(qfBaseURL, src)
		if validWebURL(full) && !seen[full] {
			seen[full] = true
			images = append(images, full)
		}
	})
	if len(images) > 6 {
		images = images[:6]
	}
	return filter.NormalizeText(container.Text()), images
}
