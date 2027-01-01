package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func bookmarkFixture(n int) []Bookmark {
	items := make([]Bookmark, n)
	for i := range items {
		items[i] = Bookmark{fmt.Sprintf("文档 %d", i), fmt.Sprintf("https://site%d.test/", i), "开发 / Go"}
	}
	return items
}

func TestBookmarksEntrypoints(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir("data", 0700); err != nil {
		t.Fatal(err)
	}
	// A synthetic project marker keeps dataDir() inside this test.
	if err := os.WriteFile(filepath.Join("data", "user_data.db"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "data", "bookmarks.json")
	if !strings.EqualFold(bookmarkFile(), path) {
		t.Fatal("unexpected data directory")
	}
	a := &App{plugins: &pluginStore{installed: map[string]installedPlugin{}}}
	_, search := a.SearchBookmarks("")
	_, list := a.ListBookmarks(BookmarkFilter{})
	_, preview := a.PreviewBookmarks("file")
	_, merge := a.ImportBookmarks(nil, false)
	_, export := a.ExportBookmarks()
	for i, err := range []error{search, list, preview, merge, export, a.SaveBookmark("", Bookmark{}), a.DeleteBookmark(""), a.ClearBookmarks()} {
		if !errors.Is(err, errPluginInactive) {
			t.Errorf("entry %d: %v", i, err)
		}
	}
	a.plugins.installed["ggdesk.bookmarks"] = installedPlugin{enabled: true}
	if got, err := a.SearchBookmarks(""); err != nil || len(got) != 0 {
		t.Fatalf("empty search: %v %v", got, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("search created storage: %v", err)
	}
	if _, err := a.ImportBookmarks(bookmarkFixture(80), false); err != nil {
		t.Fatal(err)
	}
	delete(a.plugins.installed, "ggdesk.bookmarks")
	if _, err := a.SearchBookmarks(""); !errors.Is(err, errPluginInactive) {
		t.Fatalf("search after removal: %v", err)
	}
	if err := a.ClearBookmarks(); !errors.Is(err, errPluginInactive) {
		t.Fatalf("clear after removal: %v", err)
	}
	a.plugins.installed["ggdesk.bookmarks"] = installedPlugin{enabled: true}
	if got, err := a.SearchBookmarks(""); err != nil || len(got) != 24 {
		t.Fatalf("launcher: %d, %v", len(got), err)
	}
	if page, err := a.ListBookmarks(BookmarkFilter{Offset: 40}); err != nil || len(page.Items) != 40 || page.Total != 80 {
		t.Fatalf("management: %#v, %v", page, err)
	}
	if err := a.ClearBookmarks(); err != nil {
		t.Fatal(err)
	}
}

func TestBookmarksSearch(t *testing.T) {
	items := bookmarkFixture(81)
	items = append(items,
		Bookmark{"微信文档", "https://wx.example.test/", "工作 / 工具"},
		Bookmark{"Visual Studio Code", "https://code.test/", "Work"},
		Bookmark{"开发", "https://example.test/", ""},
	)
	idx := indexBookmarks(items)
	for _, q := range []struct{ query, want string }{
		{"微信", "微信文档"}, {"WEIXIN", "微信文档"}, {"wxwd", "微信文档"},
		{"Gongzuo 微信", "微信文档"}, {"gj wx.example", "微信文档"},
		{"visualstudio", "Visual Studio Code"}, {"VSC", "Visual Studio Code"},
		{"work CODE.TEST", "Visual Studio Code"}, {"开发", "开发"}, {"site80.test", "文档 80"},
	} {
		got := idx.page(BookmarkFilter{Query: q.query}, 24)
		if len(got.Items) == 0 || got.Items[0].Title != q.want {
			t.Errorf("%q: got %v, want %q", q.query, got.Items, q.want)
		}
	}
	got := idx.page(BookmarkFilter{IncludeFolders: true}, 24)
	if len(got.Items) != 24 || got.Total != len(items) || len(got.Folders) != 4 {
		t.Fatalf("empty query: %#v", got)
	}
	p := idx.page(BookmarkFilter{Folder: "开发 / Go", Offset: 120}, 40)
	if p.Total != 81 || p.Count != 84 || p.Offset != 80 || !slices.Equal(p.Items, items[80:81]) {
		t.Fatalf("last page: %#v", p)
	}
	if got := idx.page(BookmarkFilter{Unfiled: true}, 40); got.Total != 1 || got.Items[0].Title != "开发" {
		t.Fatalf("unfiled: %#v", got)
	}
	raw, err := json.Marshal(items[0])
	if err != nil || string(raw) != `{"title":"文档 0","url":"https://site0.test/","folder":"开发 / Go"}` {
		t.Fatalf("launcher contract: %s %v", raw, err)
	}
}

func TestBookmarksChineseDomainAndReadings(t *testing.T) {
	b, err := cleanBookmark(Bookmark{"重庆音乐", "https://例子.测试/", "收藏"})
	if err != nil || b.URL != "https://xn--fsqu00a.xn--0zwm56d/" {
		t.Fatalf("IDN: %#v %v", b, err)
	}
	idx := indexBookmarks([]Bookmark{b})
	for _, query := range []string{"例子.测试", "XN--FSQU00A", "chongqing", "yinyue", "cqyy", "shoucang"} {
		if len(idx.page(BookmarkFilter{Query: query}, 24).Items) != 1 {
			t.Errorf("missing query %q", query)
		}
	}
}

func TestBookmarksLifecycle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data", "bookmarks.json")
	source := filepath.Join(dir, "Bookmarks")
	if err := os.WriteFile(source, []byte(`{"roots":{"other":{"name":"Bar","children":[
		{"type":"url","name":"new","url":"https://EXAMPLE.test/"},
		{"type":"url","name":"second","url":"http://example.test/"},
		{"type":"url","name":"duplicate","url":"https://example.test:443/"}
	]}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	var store bookmarkStore
	first := Bookmark{"old", "https://example.test/", "保留"}
	if err := store.save(path, "", first); err != nil {
		t.Fatal(err)
	}
	if err := store.save(path, "", first); err == nil {
		t.Fatal("manual duplicate accepted")
	}
	before, err := store.read(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := readBookmarkPreview(source, before)
	if err != nil || !slices.Equal(p.Existing, []int{0}) || p.Duplicates != 1 || p.File != "Bookmarks" {
		t.Fatalf("preview: %#v, %v", p, err)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	check := func(want ...Bookmark) {
		t.Helper()
		var reopened bookmarkStore
		got, err := reopened.read(path)
		if err != nil || !slices.Equal(got.items, want) {
			t.Fatalf("reopened: %#v, %v, want %#v", got, err, want)
		}
	}
	check(first)
	if got, err := store.merge(path, p.Items, false); err != nil || got != (BookmarkImportResult{Added: 1, Skipped: 1}) {
		t.Fatalf("skip: %#v, %v", got, err)
	}
	check(first, p.Items[1])
	if got, err := store.merge(path, p.Items, true); err != nil || got != (BookmarkImportResult{Updated: 1, Skipped: 1}) {
		t.Fatalf("update: %#v, %v", got, err)
	}
	check(p.Items...)
	if _, err := store.merge(path, []Bookmark{first, {URL: "file:///a"}}, true); err == nil {
		t.Fatal("invalid import was not rejected")
	}
	check(p.Items...)
	if err := store.save(path, p.Items[0].URL, p.Items[1]); err == nil {
		t.Fatal("edit overwrote another bookmark")
	}
	if err := store.save(path, first.URL, Bookmark{"updated", "https://new.test", "A/B"}); err != nil {
		t.Fatal(err)
	}
	if err := store.remove(path, p.Items[1].URL); err != nil {
		t.Fatal(err)
	}
	check(Bookmark{"updated", "https://new.test/", "A / B"})
	if !slices.Equal(before.items, []Bookmark{first}) {
		t.Fatal("mutation modified an earlier snapshot")
	}
	if err := store.clear(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) || store.idx != nil {
		t.Fatalf("clear: %v", err)
	}
	check()
}

func TestBookmarksNoImplicitSources(t *testing.T) {
	dir := t.TempDir()
	for _, kind := range []string{"file", "chrome", "edge", "brave"} {
		opts, err := bookmarkDialog(kind, dir)
		if err != nil || (kind == "file" && opts.DefaultDirectory != "") ||
			(kind != "file" && !strings.HasPrefix(opts.DefaultDirectory, dir+string(os.PathSeparator))) {
			t.Fatalf("source %q: %#v, %v", kind, opts, err)
		}
	}
	if _, err := bookmarkDialog("../other", dir); err == nil {
		t.Fatal("arbitrary source accepted")
	}
	for _, path := range []string{"Bookmarks", "//host/share/Bookmarks", "http://host/Bookmarks"} {
		if err := checkBookmarkPath(path); err == nil {
			t.Errorf("non-local path allowed: %q", path)
		}
	}
	var store bookmarkStore
	path := filepath.Join(dir, "bookmarks.json")
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.save(path, "", bookmarkFixture(1)[0]); err == nil {
		t.Fatal("invalid store overwritten")
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "broken" {
		t.Fatalf("store changed: %q %v", raw, err)
	}
}

func TestBookmarksExportFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "export")
	want := bookmarkFixture(2)
	if err := writeBookmarkExport(name, want); err != nil {
		t.Fatal(err)
	}
	if err := writeBookmarkExport(name, want[:1]); err == nil {
		t.Fatal("overwrote unconfirmed .html path")
	}
	p, err := readBookmarkPreview(name+".html", indexBookmarks(nil))
	if err != nil || !slices.Equal(p.Items, want) {
		t.Fatalf("reopen export: %#v, %v", p, err)
	}
}

func TestBookmarksConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	var store bookmarkStore
	path := filepath.Join(t.TempDir(), "bookmarks.json")
	const count = 6
	for _, b := range bookmarkFixture(count) {
		wg.Go(func() {
			if err := store.save(path, "", b); err != nil {
				t.Error(err)
			}
			idx, err := store.read(path)
			if err != nil {
				t.Error(err)
				return
			}
			idx.page(BookmarkFilter{Query: "wd"}, 24)
		})
	}
	wg.Wait()
	got, err := store.read(path)
	if err != nil || len(got.items) != count {
		t.Fatalf("concurrent saves: %#v, %v", got, err)
	}
}

func BenchmarkBookmarksSearch(b *testing.B) {
	idx := indexBookmarks(bookmarkFixture(bookmarkMaxCount))
	for _, q := range []string{"", "wd", "开发 site49999.test", "missing"} {
		b.Run(q, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				idx.page(BookmarkFilter{Query: q}, 24)
			}
		})
	}
}
