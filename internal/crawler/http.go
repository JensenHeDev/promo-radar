package crawler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const maxHTML = 3 << 20

var errRequest = errors.New("来源请求失败")
var errLarge = errors.New("网页过大")

func cleanDetail(s *goquery.Selection) {
	s.Find("script,style,noscript,iframe,template,[hidden],.signature,.ad,.advertisement,.quote").Remove()
	s.Find("br").AfterHtml(" ")
	blocks := s.Find("p,li,div,section,blockquote")
	blocks.BeforeHtml(" ")
	blocks.AfterHtml(" ")
}

func validWebURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil
}

func sameSite(base, target string) bool {
	a, e := url.Parse(base)
	if e != nil || !validWebURL(target) {
		return false
	}
	b, _ := url.Parse(target)
	return strings.EqualFold(a.Host, b.Host) && (a.Scheme != "https" || b.Scheme == "https")
}
func siteClient(base string) *http.Client {
	return &http.Client{Timeout: 9 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || !sameSite(base, req.URL.String()) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
}

func wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// HTTP errors deliberately omit request URLs and response bodies.
func fetch(ctx context.Context, cli *http.Client, target string, retries int, base time.Duration) (int, string, error) {
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			return 0, "", ctx.Err()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return 0, "", errRequest
		}
		req.Header.Set("User-Agent", defaultUA)
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
		req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
		delay := min(base<<min(attempt, 5), 5*time.Second)
		resp, err := cli.Do(req)
		if err == nil {
			status := resp.StatusCode
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxHTML+1))
			resp.Body.Close()
			if len(body) > maxHTML {
				return status, "", errLarge
			}
			transient := status == 408 || status == 429 || status >= 500 && status <= 599
			if readErr == nil && (!transient || attempt >= retries) {
				if status != 200 {
					return status, "", nil
				}
				return status, string(body), nil
			}
			if raw := resp.Header.Get("Retry-After"); raw != "" {
				if secs, e := strconv.Atoi(raw); e == nil && secs > 0 {
					if secs > 8 {
						return status, "", nil
					}
					delay = max(delay, time.Duration(secs)*time.Second)
				} else if at, e := http.ParseTime(raw); e == nil {
					if time.Until(at) > 8*time.Second {
						return status, "", nil
					}
					delay = max(delay, time.Until(at))
				}
			}
		}
		if err := ctx.Err(); err != nil {
			return 0, "", err
		}
		if attempt >= retries {
			return 0, "", errRequest
		}
		if err := wait(ctx, delay); err != nil {
			return 0, "", err
		}
	}
}
