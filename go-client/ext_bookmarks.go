package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const bookmarksExtensionID = "ggdesk.bookmarks"

func bookmarkFile() string {
	return filepath.Join(dataDir(), "bookmarks.json")
}

func (a *App) SearchBookmarks(query string) ([]Bookmark, error) {
	if err := a.requireExtension(bookmarksExtensionID); err != nil {
		return nil, err
	}
	idx, err := bookmarkLibrary.read(bookmarkFile())
	if err != nil {
		return nil, err
	}
	return idx.page(BookmarkFilter{Query: query}, 24).Items, nil
}

func (a *App) ListBookmarks(filter BookmarkFilter) (BookmarkPage, error) {
	if err := a.requireExtension(bookmarksExtensionID); err != nil {
		return BookmarkPage{}, err
	}
	idx, err := bookmarkLibrary.read(bookmarkFile())
	if err != nil {
		return BookmarkPage{}, err
	}
	return idx.page(filter, 40), nil
}

func (a *App) SaveBookmark(previousURL string, item Bookmark) error {
	if err := a.requireExtension(bookmarksExtensionID); err != nil {
		return err
	}
	return bookmarkLibrary.save(bookmarkFile(), previousURL, item)
}

func (a *App) DeleteBookmark(target string) error {
	if err := a.requireExtension(bookmarksExtensionID); err != nil {
		return err
	}
	return bookmarkLibrary.remove(bookmarkFile(), target)
}

func (a *App) ClearBookmarks() error {
	if err := a.requireExtension(bookmarksExtensionID); err != nil {
		return err
	}
	return bookmarkLibrary.clear(bookmarkFile())
}

func (a *App) ImportBookmarks(items []Bookmark, replace bool) (BookmarkImportResult, error) {
	if err := a.requireExtension(bookmarksExtensionID); err != nil {
		return BookmarkImportResult{}, err
	}
	return bookmarkLibrary.merge(bookmarkFile(), items, replace)
}

// This is called only after the user picks an import source. Do not discover
// profiles or open a default Bookmarks file on startup or during searches.
func bookmarkDialog(source, local string) (wailsruntime.OpenDialogOptions, error) {
	opts := wailsruntime.OpenDialogOptions{
		Title: "选择书签文件",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "书签 HTML / JSON", Pattern: "*.html;*.htm;*.json"},
			{DisplayName: "所有文件", Pattern: "*.*"},
		},
	}
	var browser string
	switch source {
	case "file":
		return opts, nil
	case "chrome":
		browser = filepath.Join("Google", "Chrome")
	case "edge":
		browser = filepath.Join("Microsoft", "Edge")
	case "brave":
		browser = filepath.Join("BraveSoftware", "Brave-Browser")
	default:
		return opts, errors.New("未知书签来源")
	}
	if local == "" {
		return opts, errors.New("未找到本机浏览器目录")
	}
	opts.DefaultDirectory = filepath.Join(local, browser, "User Data")
	opts.Title = "选择浏览器个人资料目录中的 Bookmarks 文件"
	opts.Filters[0] = wailsruntime.FileFilter{DisplayName: "浏览器书签 (Bookmarks)", Pattern: "Bookmarks"}
	return opts, nil
}

func readBookmarkPreview(path string, idx *bookmarkIndex) (BookmarkPreview, error) {
	if err := checkBookmarkPath(path); err != nil {
		return BookmarkPreview{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return BookmarkPreview{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return BookmarkPreview{}, errors.New("请选择普通书签文件")
	}
	if info.Size() > bookmarkMaxBytes {
		return BookmarkPreview{}, errBookmarkSize
	}
	data, err := io.ReadAll(io.LimitReader(f, bookmarkMaxBytes+1))
	if err != nil {
		return BookmarkPreview{}, err
	}
	p, err := parseBookmarks(data)
	if err != nil {
		return BookmarkPreview{}, err
	}
	p.File = filepath.Base(path)
	for i, b := range p.Items {
		if _, found := idx.byURL[b.URL]; found {
			p.Existing = append(p.Existing, i)
		}
	}
	return p, nil
}

func (a *App) PreviewBookmarks(source string) (BookmarkPreview, error) {
	if err := a.requireExtension(bookmarksExtensionID); err != nil {
		return BookmarkPreview{}, err
	}
	if a.ctx == nil {
		return BookmarkPreview{}, errors.New("应用尚未就绪")
	}
	opts, err := bookmarkDialog(source, os.Getenv("LOCALAPPDATA"))
	if err != nil {
		return BookmarkPreview{}, err
	}
	if opts.DefaultDirectory != "" {
		if err := checkBookmarkPath(opts.DefaultDirectory); err != nil {
			return BookmarkPreview{}, errors.New("未找到本机浏览器目录")
		}
		if info, err := os.Stat(opts.DefaultDirectory); err != nil || !info.IsDir() {
			return BookmarkPreview{}, errors.New("未找到本机浏览器目录")
		}
	}
	path, err := wailsruntime.OpenFileDialog(a.ctx, opts)
	if err != nil || path == "" {
		return BookmarkPreview{}, err
	}
	if err := a.requireExtension(bookmarksExtensionID); err != nil {
		return BookmarkPreview{}, err
	}
	idx, err := bookmarkLibrary.read(bookmarkFile())
	if err != nil {
		return BookmarkPreview{}, err
	}
	return readBookmarkPreview(filepath.Clean(path), idx)
}

func (a *App) ExportBookmarks() (int, error) {
	if err := a.requireExtension(bookmarksExtensionID); err != nil {
		return 0, err
	}
	if a.ctx == nil {
		return 0, errors.New("应用尚未就绪")
	}
	idx, err := bookmarkLibrary.read(bookmarkFile())
	if err != nil {
		return 0, err
	}
	if len(idx.items) == 0 {
		return 0, errors.New("没有可导出的书签")
	}
	path, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		Title:           "导出书签",
		DefaultFilename: "bookmarks-" + time.Now().Format("20060102-150405") + ".html",
		Filters:         []wailsruntime.FileFilter{{DisplayName: "Netscape HTML", Pattern: "*.html"}},
	})
	if err != nil || path == "" {
		return 0, err
	}
	if err := a.requireExtension(bookmarksExtensionID); err != nil {
		return 0, err
	}
	if err := writeBookmarkExport(filepath.Clean(path), idx.items); err != nil {
		return 0, err
	}
	return len(idx.items), nil
}

func writeBookmarkExport(path string, items []Bookmark) error {
	ext := strings.ToLower(filepath.Ext(path))
	appendExtension := ext != ".html" && ext != ".htm"
	if appendExtension {
		path += ".html"
	}
	if err := checkBookmarkPath(path); err != nil {
		return err
	}
	raw, err := exportBookmarkHTML(items)
	if err != nil {
		return err
	}
	if !appendExtension {
		return writePluginFile(filepath.Dir(path), path, raw)
	}
	// The save dialog did not confirm overwriting this suffixed name.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return errors.New("同名 HTML 文件已存在，请重新选择导出文件名")
	}
	if err != nil {
		return err
	}
	_, writeErr := f.Write(raw)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		os.Remove(path)
		return err
	}
	return nil
}
