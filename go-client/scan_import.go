package main

import (
	"database/sql"
	"path/filepath"
	"strings"
	"time"
)

// Arguments identify launch profiles. Preserve their case; Windows paths
// are compared case-insensitively. A packaged app is identified by its AUMID.
type scanTarget struct{ path, args string }

func linkAppID(target, args string) (string, bool) {
	const prefix = `shell:AppsFolder\`
	if strings.EqualFold(filepath.Base(target), "explorer.exe") && len(args) > len(prefix) && strings.EqualFold(args[:len(prefix)], prefix) {
		return args[len(prefix):], true
	}
	return "", false
}

func scanKey(exe, link, args, source string) scanTarget {
	exe = strings.TrimSpace(exe)
	if exe == "" {
		exe = strings.TrimSpace(link)
	}
	if id, ok := linkAppID(exe, args); ok {
		exe, source = id, "uwp"
	}
	if source == "uwp" || looksLikeURL(exe) || strings.EqualFold(filepath.Ext(exe), ".lnk") {
		args = ""
	}
	if looksLikeURL(exe) {
		return scanTarget{path: exe}
	}
	return scanTarget{normalizeTarget(exe), strings.TrimSpace(args)}
}

type scanIndex struct {
	targets map[scanTarget]string
}

func (index scanIndex) remember(r ScanResult) {
	index.targets[scanKey(r.ExePath, r.LnkPath, r.Args, r.SourceType)] = r.Category
}

func (index scanIndex) contains(r ScanResult) bool {
	_, ok := index.lookup(r)
	return ok
}

func (index scanIndex) lookup(r ScanResult) (string, bool) {
	if category, found := index.targets[scanKey(r.ExePath, r.LnkPath, r.Args, r.SourceType)]; found {
		return category, true
	}
	key := normalizeTarget(r.LnkPath)
	if key == "" {
		return "", false
	}
	// Only path-based entries launch the link itself. Resolved entries can
	// have an obsolete link path after the user changed a launch profile.
	category, found := index.targets[scanTarget{path: key}]
	return category, found
}

func loadScanIndex(q interface {
	Query(string, ...any) (*sql.Rows, error)
}) (scanIndex, error) {
	idx := scanIndex{targets: map[scanTarget]string{}}
	rows, err := q.Query(`SELECT COALESCE(exe_path,''),COALESCE(lnk_path,''),COALESCE(args,''),COALESCE(source_type,''),COALESCE(category,'默认') FROM shortcuts WHERE deleted_at IS NULL`)
	if err != nil {
		return idx, err
	}
	defer rows.Close()
	var paths, categories []string
	for rows.Next() {
		var r ScanResult
		if err := rows.Scan(&r.ExePath, &r.LnkPath, &r.Args, &r.SourceType, &r.Category); err != nil {
			return idx, err
		}
		idx.remember(r)
		if r.SourceType == "desktop_link" && r.ExePath == "" && strings.EqualFold(filepath.Ext(r.LnkPath), ".lnk") {
			paths = append(paths, r.LnkPath)
			categories = append(categories, r.Category)
		}
	}
	if err := rows.Err(); err != nil || len(paths) == 0 {
		return idx, err
	}
	// Launch the original link, but match aliases from other scan sources
	// by the current program and arguments. Explicit library entries win.
	targets, args := scanLinkTargets(paths)
	for i, target := range targets {
		if target == "" {
			continue
		}
		key := scanKey(target, "", args[i], "desktop")
		if _, exists := idx.targets[key]; !exists {
			idx.targets[key] = categories[i]
		}
	}
	return idx, nil
}

// Reconcile visible scan rows after a desktop migration or a restore without
// traversing the filesystem or sending candidate arrays over the bridge.
func (a *App) ScanLibraryMatches(items []ScanResult) (map[int]string, error) {
	if err := a.ensureDB(); err != nil {
		return nil, err
	}
	index, err := loadScanIndex(a.currentDB())
	if err != nil {
		return nil, err
	}
	matches := map[int]string{}
	for i, item := range items {
		if category, found := index.lookup(item); found {
			matches[i] = category
		}
	}
	return matches, nil
}

// Additions are insert-only. Rescanning must not reset names, categories,
// aliases or launch options that were edited in the library.
func (a *App) AddScanResults(results []ScanResult) (int, error) {
	if err := a.ensureDB(); err != nil {
		return 0, err
	}
	tx, err := a.currentDB().Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	existing, err := loadScanIndex(tx)
	if err != nil {
		return 0, err
	}
	var order int
	if err := tx.QueryRow("SELECT COALESCE(MAX(sort_order),0) FROM shortcuts").Scan(&order); err != nil {
		return 0, err
	}
	add, err := tx.Prepare(`INSERT INTO shortcuts (name,exe_path,lnk_path,source_type,args,category,added_at,sort_order) VALUES (?,?,?,?,?,?,?,?)`)
	if err != nil {
		return 0, err
	}
	defer add.Close()
	categories := map[string]bool{}
	count := 0
	now := time.Now().Format(time.RFC3339)
	for _, r := range results {
		r.ExePath = strings.TrimSpace(r.ExePath)
		r.LnkPath = strings.TrimSpace(r.LnkPath)
		if !r.Selected || (r.ExePath == "" && r.LnkPath == "") || existing.contains(r) {
			continue
		}
		r.Name = strings.TrimSpace(r.Name)
		if r.Name == "" {
			path := r.ExePath
			if path == "" {
				path = r.LnkPath
			}
			r.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		}
		r.Category = strings.TrimSpace(r.Category)
		if r.Category == "" {
			r.Category = scanCategory(r)
		}
		if !categories[r.Category] {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO categories(name,sort_order) VALUES (?,(SELECT COALESCE(MAX(sort_order),0)+1 FROM categories))`, r.Category); err != nil {
				return 0, err
			}
			categories[r.Category] = true
		}
		if r.SourceType == "uwp" {
			r.Args = uwpArgs(r)
		}
		order++
		if _, err := add.Exec(r.Name, r.ExePath, r.LnkPath, r.SourceType, r.Args, r.Category, now, order); err != nil {
			return 0, err
		}
		count++
		existing.remember(r)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}
