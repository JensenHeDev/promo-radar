package crawler

import "testing"

func TestParseQFListAndHotHTML(t *testing.T) {
	sample := `
	<ul>
	  <li class="article-list top"><a href="/post/87595">置顶广告</a><span>09-03</span></li>
	  <li class="article-list"><a href="/post/899246">招行 体验金虹包</a><span>17:50</span></li>
	</ul>
	<ul class="hot-list" data-range="today">
	  <li class="hot-item"><a class="hot-link" href="/post/893519" title="建行">建行</a></li>
	</ul>`
	posts := ParseQFListHTML(sample)
	hot := ParseQFHotHTML(sample)
	if len(posts) != 1 || posts[0].TID != "899246" {
		t.Fatalf("unexpected posts: %+v", posts)
	}
	if len(hot) != 1 || hot[0].TID != "893519" {
		t.Fatalf("unexpected hot: %+v", hot)
	}
}

func TestPaginationURLHelpers(t *testing.T) {
	if got := KanongPageURL("https://www.51kanong.com/yh-282-1.htm", 2); got != "https://www.51kanong.com/yh-282-2.htm" {
		t.Fatalf("KanongPageURL got %s", got)
	}
	if got := QFPageURL("http://v.qfxbw.com/category/zuankeba", 1); got != "http://v.qfxbw.com/category/zuankeba" {
		t.Fatalf("QFPageURL p1 got %s", got)
	}
	if got := QFPageURL("http://v.qfxbw.com/category/zuankeba", 3); got != "http://v.qfxbw.com/category/zuankeba?page=3" {
		t.Fatalf("QFPageURL p3 got %s", got)
	}
}
