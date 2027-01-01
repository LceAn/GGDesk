package main

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestBookmarksNetscape(t *testing.T) {
	input := "\ufeff" + `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<TITLE>Bookmarks</TITLE>
<DL><p>
<DT><H3>学习 &amp; 工作</H3>
<DL><p>
<DT><A ICON="data:image/png;base64,xx" HREF="HTTPS://EXAMPLE.TEST:443?a=1&amp;b=2#One"> Go &amp; <b>中文</b></A>
<DT><a href='https://example.test/?a=1&amp;b=2#One'>another</a>
<DT><H3>API</H3>
<DL><p><DT><A href="http://example.test:80"> </A></DL>
<DT><a href="javascript:alert(1)">unsafe</a>
<DT><a href="file:///C:/hello">local</a>
<DT><a>No URL</a>
</DL>
<DT><a href=https://other.test/ok>Root</a>
</DL>`
	p, err := parseBookmarks([]byte(input))
	want := []Bookmark{
		{"Go & 中文", "https://example.test/?a=1&b=2#One", "学习 & 工作"},
		{"example.test", "http://example.test/", "学习 & 工作 / API"},
		{"Root", "https://other.test/ok", ""},
	}
	if err != nil || !slices.Equal(p.Items, want) || p.Invalid != 3 || p.Duplicates != 1 {
		t.Fatalf("preview: %#v, %v", p, err)
	}
}

func TestBookmarksChromium(t *testing.T) {
	p, err := parseBookmarks([]byte(`{"roots":{
		"other":{"type":"folder","children":[{"type":"url","url":"https://go.test/Doc","name":"duplicate"}]},
		"bookmark_bar":{"type":"folder","name":"书签栏","children":[
			{"type":"folder","name":"开发","children":[
				{"type":"url","url":"https://go.test/Doc","name":"文档"},
				{"type":"url","url":"https://go.test/doc","name":"Docs"},
				{"type":"url","url":"chrome://settings","name":"settings"}]},
			{"type":"url","url":"https://go.test/Doc#x","name":"锚点"}
		]}
	}}`))
	want := []Bookmark{
		{"文档", "https://go.test/Doc", "书签栏 / 开发"},
		{"Docs", "https://go.test/doc", "书签栏 / 开发"},
		{"锚点", "https://go.test/Doc#x", "书签栏"},
	}
	if err != nil || !slices.Equal(p.Items, want) || p.Invalid != 1 || p.Duplicates != 1 {
		t.Fatalf("preview: %#v, %v", p, err)
	}
}

func TestBookmarksRoundTrip(t *testing.T) {
	want := []Bookmark{
		{"首页", "https://example.test/", ""},
		{`</A><img src=x>&"'`, "https://example.test/中文?x=A%2FB&y=2#docs", "工作 & <笔记>"},
		{"Source", "https://example.test/2", "工作 & <笔记> / Go"},
		{"More", "https://more.test/", "资料"},
	}
	data, err := exportBookmarkHTML(want)
	if err != nil || bytes.Contains(data, []byte("<img")) {
		t.Fatalf("unsafe export %q, %v", data, err)
	}
	got, err := parseBookmarks(data)
	if err != nil || !slices.Equal(got.Items, want) {
		t.Fatalf("round trip: %#v, %v", got, err)
	}
}

func TestBookmarksRejectMalformed(t *testing.T) {
	for _, raw := range []string{"", "[]", "{}", `{"roots":{}`, "not JSON", "<html><a href='https://example.test'>test</a></html>", "\xff"} {
		if _, err := parseBookmarks([]byte(raw)); err == nil {
			t.Errorf("accepted input %q", raw)
		}
	}
	if _, err := parseBookmarks([]byte(strings.Repeat("<DL>", bookmarkMaxDepth+2))); !errors.Is(err, errBookmarkDepth) {
		t.Fatalf("depth: %v", err)
	}
	for _, raw := range []string{"javascript:alert(0)", "file://host", "https:", "http:relative", "//host", "https://:443/",
		"http://a:65536", "http://a:-1", "http://a:0/", "http://[bad]/", "http://x:y:99/", "https://a@b/", "https://a\\b", "https://a/\nfoo", "https://a b/", "https://a/%ZZ"} {
		if _, err := cleanBookmark(Bookmark{URL: raw}); !errors.Is(err, errBookmarkURL) {
			t.Errorf("accepted URL %q", raw)
		}
	}
}
