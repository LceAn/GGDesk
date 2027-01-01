package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/idna"
)

const (
	bookmarkMaxBytes  = 32 << 20
	bookmarkMaxCount  = 50000
	bookmarkMaxDepth  = 64
	bookmarkSeparator = " / "
)

type Bookmark struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Folder string `json:"folder"`
}

type BookmarkPreview struct {
	File       string     `json:"file"`
	Format     string     `json:"format"`
	Items      []Bookmark `json:"items"`
	Existing   []int      `json:"existing"`
	Invalid    int        `json:"invalid"`
	Duplicates int        `json:"duplicates"`
}

var (
	errBookmarkURL   = errors.New("请输入有效的 HTTP 或 HTTPS 网址")
	errBookmarkDepth = errors.New("书签文件夹层级过深")
	errBookmarkSize  = errors.New("书签文件超过 32 MiB 或 50000 条")
)

// Only the scheme, host, default port and empty path are interchangeable.
// Paths, escaped separators, query order and anchors can identify different pages.
func cleanBookmark(b Bookmark) (Bookmark, error) {
	raw := strings.TrimSpace(b.URL)
	if len(raw) > 8192 || strings.ContainsAny(raw, "\\\"<>") ||
		strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return Bookmark{}, errBookmarkURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || strings.HasSuffix(u.Host, ":") {
		return Bookmark{}, errBookmarkURL
	}
	host := strings.ToLower(u.Hostname())
	if strings.HasPrefix(u.Host, "[") {
		addr, err := netip.ParseAddr(host)
		if err != nil || !addr.Is6() || addr.Zone() != "" {
			return Bookmark{}, errBookmarkURL
		}
		host = "[" + addr.String() + "]"
	} else {
		if strings.ContainsAny(host, "[]:%") {
			return Bookmark{}, errBookmarkURL
		}
		if strings.IndexFunc(host, func(r rune) bool { return r >= utf8.RuneSelf }) >= 0 {
			host, err = idna.Lookup.ToASCII(host)
			if err != nil || host == "" {
				return Bookmark{}, errBookmarkURL
			}
		}
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return Bookmark{}, errBookmarkURL
		}
		if !((u.Scheme == "http" && n == 80) || (u.Scheme == "https" && n == 443)) {
			host += ":" + strconv.Itoa(n)
		}
	}
	// Preserve Unicode and the original escaping of paths and fragments.
	_, tail, ok := strings.Cut(raw, "://")
	if !ok {
		return Bookmark{}, errBookmarkURL
	}
	if i := strings.IndexAny(tail, "/?#"); i >= 0 {
		tail = tail[i:]
	} else {
		tail = ""
	}
	if !strings.HasPrefix(tail, "/") {
		tail = "/" + tail
	}
	b.URL = u.Scheme + "://" + host + tail
	if len(b.URL) > 8192 {
		return Bookmark{}, errBookmarkURL
	}
	b.Title = strings.Join(strings.Fields(b.Title), " ")
	if b.Title == "" {
		b.Title = strings.ToLower(u.Hostname())
	}
	parts := strings.FieldsFunc(b.Folder, func(r rune) bool { return r == '/' })
	folder := parts[:0]
	for _, part := range parts {
		if name := strings.Join(strings.Fields(part), " "); name != "" {
			folder = append(folder, name)
		}
	}
	b.Folder = strings.Join(folder, bookmarkSeparator)
	if len(folder) > bookmarkMaxDepth || utf8.RuneCountInString(b.Title) > 512 || utf8.RuneCountInString(b.Folder) > 1024 ||
		strings.IndexFunc(b.Title, unicode.IsControl) >= 0 || strings.IndexFunc(b.Folder, unicode.IsControl) >= 0 {
		return Bookmark{}, errors.New("书签标题或文件夹过长，或含有无效字符")
	}
	return b, nil
}

func parseBookmarks(raw []byte) (BookmarkPreview, error) {
	if len(raw) > bookmarkMaxBytes {
		return BookmarkPreview{}, errBookmarkSize
	}
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))
	if len(raw) == 0 || !utf8.Valid(raw) {
		return BookmarkPreview{}, errors.New("请选择非空的 UTF-8 书签文件")
	}
	p := BookmarkPreview{Items: []Bookmark{}, Existing: []int{}}
	seen := make(map[string]bool)
	total := 0
	add := func(item Bookmark) error {
		if len(p.Items)+p.Invalid+p.Duplicates >= bookmarkMaxCount {
			return errBookmarkSize
		}
		b, err := cleanBookmark(item)
		switch {
		case err != nil:
			p.Invalid++
		case seen[b.URL]:
			p.Duplicates++
		default:
			total += len(b.URL) + len(b.Title) + len(b.Folder)
			if total > bookmarkMaxBytes {
				return errBookmarkSize
			}
			seen[b.URL] = true
			p.Items = append(p.Items, b)
		}
		return nil
	}
	var err error
	switch raw[0] {
	case '{':
		p.Format = "Chromium JSON"
		err = parseChromiumBookmarks(raw, add)
	case '<':
		p.Format = "Netscape HTML"
		err = parseNetscapeBookmarks(raw, add)
	default:
		err = errors.New("仅支持 Netscape HTML 和 Chromium Bookmarks JSON")
	}
	if err != nil {
		return BookmarkPreview{}, err
	}
	return p, nil
}

func parseChromiumBookmarks(raw []byte, add func(Bookmark) error) error {
	type node struct {
		Name, Type, URL string
		Children        []node
	}
	var doc struct{ Roots map[string]node }
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Roots) == 0 {
		return errors.New("不是有效的 Chromium Bookmarks 文件")
	}
	// Stable order also determines which copy wins when several roots share a URL.
	keys := make([]string, 0, len(doc.Roots))
	for key := range doc.Roots {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var walk func(node, string, int) error
	walk = func(n node, path string, depth int) error {
		if n.Type == "url" || (n.Type == "" && n.URL != "") {
			return add(Bookmark{Title: n.Name, URL: n.URL, Folder: path})
		}
		if depth >= bookmarkMaxDepth {
			return errBookmarkDepth
		}
		if len(path)+len(n.Name) > 4096 {
			return errors.New("书签文件夹名称过长")
		}
		if path != "" {
			path += bookmarkSeparator
		}
		path += n.Name
		for _, child := range n.Children {
			if err := walk(child, path, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	for _, key := range keys {
		root := doc.Roots[key]
		if root.Name == "" {
			root.Name = key
		}
		if err := walk(root, "", 0); err != nil {
			return err
		}
	}
	return nil
}

// Netscape exports commonly omit </DT> and </P>. Track the DL stack directly;
// the tokenizer decodes entities without loading icons, scripts or other URLs.
func parseNetscapeBookmarks(raw []byte, add func(Bookmark) error) error {
	z := xhtml.NewTokenizer(bytes.NewReader(raw))
	var parents []string
	var path, field, href, pending string
	var label strings.Builder
	haveList := false
	finish := func() error {
		defer label.Reset()
		tag := field
		field = ""
		switch tag {
		case "h3":
			pending = label.String()
			if len(path)+len(pending) > 4096 {
				return errors.New("书签文件夹名称过长")
			}
		case "a":
			return add(Bookmark{Title: label.String(), URL: href, Folder: path})
		}
		return nil
	}
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			if z.Err() != io.EOF || !haveList {
				return errors.New("不是有效的 Netscape 书签文件")
			}
			return finish()
		case xhtml.TextToken:
			if field != "" {
				label.Write(z.Text())
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			name, more := z.TagName()
			tag := string(name)
			switch tag {
			case "dt", "dd", "dl", "h3", "a":
				if err := finish(); err != nil {
					return err
				}
			}
			switch tag {
			case "dl":
				if len(parents) > bookmarkMaxDepth {
					return errBookmarkDepth
				}
				haveList = true
				parents = append(parents, path)
				if path != "" && pending != "" {
					path += bookmarkSeparator
				}
				path += pending
				pending = ""
			case "h3":
				field = tag
			case "a":
				if len(parents) == 0 {
					continue
				}
				field, href, pending = tag, "", ""
				for more {
					var k, v []byte
					k, v, more = z.TagAttr()
					if string(k) == "href" {
						href = string(v)
						break
					}
				}
			}
		case xhtml.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if tag == field || tag == "dt" || tag == "dl" {
				if err := finish(); err != nil {
					return err
				}
			}
			if tag == "dl" && len(parents) > 0 {
				path = parents[len(parents)-1]
				parents = parents[:len(parents)-1]
				pending = ""
			}
		}
	}
}

func exportBookmarkHTML(items []Bookmark) ([]byte, error) {
	ordered := slices.Clone(items)
	slices.SortStableFunc(ordered, func(a, b Bookmark) int { return strings.Compare(a.Folder, b.Folder) })
	var out bytes.Buffer
	out.WriteString("<!DOCTYPE NETSCAPE-Bookmark-file-1>\n")
	out.WriteString("<META HTTP-EQUIV=\"Content-Type\" CONTENT=\"text/html; charset=UTF-8\">\n")
	out.WriteString("<TITLE>Bookmarks</TITLE>\n<H1>Bookmarks</H1>\n<DL><p>\n")
	var open []string
	for _, item := range ordered {
		b, err := cleanBookmark(item)
		if err != nil {
			return nil, err
		}
		var path []string
		if b.Folder != "" {
			path = strings.Split(b.Folder, bookmarkSeparator)
		}
		common := 0
		for common < len(open) && common < len(path) && path[common] == open[common] {
			common++
		}
		out.WriteString(strings.Repeat("</DL><p>\n", len(open)-common))
		for _, name := range path[common:] {
			fmt.Fprintf(&out, "<DT><H3>%s</H3>\n<DL><p>\n", html.EscapeString(name))
		}
		fmt.Fprintf(&out, "<DT><A HREF=\"%s\">%s</A>\n", html.EscapeString(b.URL), html.EscapeString(b.Title))
		open = path
	}
	out.WriteString(strings.Repeat("</DL><p>\n", len(open)+1))
	return out.Bytes(), nil
}
