package main

import (
	"slices"
	"strings"
	"unicode"

	"github.com/mozillazg/go-pinyin"
	"golang.org/x/net/idna"
)

type BookmarkFilter struct {
	Query          string `json:"query"`
	Folder         string `json:"folder"`
	Unfiled        bool   `json:"unfiled"`
	Offset         int    `json:"offset"`
	IncludeFolders bool   `json:"includeFolders"`
}

type BookmarkPage struct {
	Items   []Bookmark `json:"items"`
	Folders []string   `json:"folders"`
	Total   int        `json:"total"`
	Count   int        `json:"count"`
	Offset  int        `json:"offset"`
}

type bookmarkIndex struct {
	items   []Bookmark
	byURL   map[string]int
	titles  []bookmarkText
	hosts   []string
	folders []string
	paths   map[string]bookmarkText
}

type bookmarkText struct {
	literal, full, initials string
}

// Keep these keys in the library snapshot, not the process-wide shortcut name
// cache. Clearing the library also releases all titles and transliterations.
func bookmarkKeys(text string) bookmarkText {
	literal := strings.ToLower(text)
	var full, initials strings.Builder
	args := pinyin.NewArgs()
	args.Heteronym = true
	multiple, unknown := false, false
	start := true
	for _, r := range literal {
		switch {
		case unicode.Is(unicode.Han, r):
			if readings := pinyin.SinglePinyin(r, args); len(readings) > 0 && readings[0] != "" {
				multiple = multiple || len(readings) > 1
				full.WriteString(readings[0])
				initials.WriteByte(readings[0][0])
			} else {
				unknown = true
			}
			start = true
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			full.WriteRune(r)
			if start {
				initials.WriteRune(r)
			}
			start = false
		default:
			start = true
		}
	}
	// Reuse GGDesk's bounded polyphonic combinations for short labels. Avoid
	// expanding very long titles or putting imported data in nameIndexCache.
	if multiple && !unknown && len(literal) <= 128 {
		aliases := buildNameIndexUncached(literal)
		full.WriteByte(0)
		full.WriteString(strings.Join(aliases.full, "\x00"))
		initials.WriteByte(0)
		initials.WriteString(strings.Join(aliases.initials, "\x00"))
	}
	return bookmarkText{literal, full.String(), initials.String()}
}

func (t bookmarkText) matches(word string) bool {
	return strings.Contains(t.literal, word) || strings.Contains(t.full, word) || strings.Contains(t.initials, word)
}

func indexBookmarks(items []Bookmark) *bookmarkIndex {
	idx := &bookmarkIndex{
		items: items, byURL: make(map[string]int, len(items)),
		titles: make([]bookmarkText, len(items)), hosts: make([]string, len(items)),
		paths: make(map[string]bookmarkText), folders: []string{},
	}
	for i, b := range items {
		idx.byURL[b.URL] = i
		idx.titles[i] = bookmarkKeys(b.Title)
		_, rest, _ := strings.Cut(b.URL, "://")
		host, _, _ := strings.Cut(rest, "/")
		domain, _, _ := strings.Cut(host, ":")
		if strings.Contains(domain, "xn--") {
			if decoded, err := idna.Lookup.ToUnicode(domain); err == nil {
				host += "\x00" + decoded
			}
		}
		idx.hosts[i] = host
		if _, exists := idx.paths[b.Folder]; !exists {
			idx.paths[b.Folder] = bookmarkKeys(b.Folder)
			idx.folders = append(idx.folders, b.Folder)
		}
	}
	slices.Sort(idx.folders)
	return idx
}

func (idx *bookmarkIndex) rank(i int, words []string) int {
	rank := 0
	t, host := idx.titles[i], idx.hosts[i]
	for _, w := range words {
		switch {
		case t.literal == w || host == w || t.full == w:
		case strings.HasPrefix(t.literal, w) || strings.HasPrefix(host, w) || strings.HasPrefix(t.full, w):
			rank = max(rank, 1)
		case strings.Contains(t.literal, w) || strings.Contains(host, w):
			rank = max(rank, 2)
		case strings.Contains(t.full, w) || strings.Contains(t.initials, w):
			rank = max(rank, 3)
		case idx.paths[idx.items[i].Folder].matches(w):
			rank = 4
		default:
			return -1
		}
	}
	return rank
}

// Rank in bounded buckets; launching never needs to sort or return the full list.
func (idx *bookmarkIndex) page(f BookmarkFilter, limit int) BookmarkPage {
	p := BookmarkPage{Items: []Bookmark{}, Count: len(idx.items)}
	if f.IncludeFolders {
		p.Folders = idx.folders
	}
	offset := min(max(0, f.Offset), len(idx.items))
	words := strings.Fields(strings.ToLower(f.Query))
	if len(words) == 0 && f.Folder == "" && !f.Unfiled {
		if offset >= p.Count && p.Count != 0 {
			offset = (p.Count - 1) / limit * limit
		}
		p.Offset, p.Total = offset, p.Count
		p.Items = append(p.Items, idx.items[offset:min(offset+limit, p.Count)]...)
		return p
	}
	var buckets [5][]int
	for i, item := range idx.items {
		if (f.Unfiled && item.Folder != "") || (f.Folder != "" && item.Folder != f.Folder) {
			continue
		}
		r := idx.rank(i, words)
		if r < 0 {
			continue
		}
		p.Total++
		if len(buckets[r]) < offset+limit {
			buckets[r] = append(buckets[r], i)
		}
	}
	if p.Total == 0 {
		return p
	}
	if offset >= p.Total {
		offset = (p.Total - 1) / limit * limit
	}
	p.Offset = offset
	for _, bucket := range buckets {
		if offset >= len(bucket) {
			offset -= len(bucket)
			continue
		}
		for _, i := range bucket[offset:] {
			p.Items = append(p.Items, idx.items[i])
			if len(p.Items) == limit {
				return p
			}
		}
		offset = 0
	}
	return p
}
