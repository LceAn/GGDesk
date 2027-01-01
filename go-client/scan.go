package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// A run owns the result order, dedupe set and pending Wails batches. The final
// return is authoritative; the batches are a read-only preview while scanning.
type scanRun struct {
	app                          *App
	options                      ScanOptions
	rules                        map[string]string
	blocklist, ignored, runtimes map[string]bool
	badPaths                     []string
	extensions                   []string
	existing                     scanIndex
	seen                         map[scanTarget]bool
	results, pending             []ScanResult
	progress                     ScanProgress
	lastProgress, lastBatch      time.Time
}

func (a *App) emitScan(event string, data any) {
	if a.scanEvent != nil {
		a.scanEvent(event, data)
	} else if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, event, data)
	}
}

func (s *scanRun) stopped() bool {
	return s.app.scanCancelled.Load() || s.progress.Limited
}

func (s *scanRun) report(phase, current string) {
	if phase == s.progress.Phase && time.Since(s.lastProgress) < 120*time.Millisecond {
		return
	}
	s.lastProgress = time.Now()
	s.progress.Phase = phase
	s.progress.Current = current
	s.progress.Found = len(s.results)
	s.app.emitScan(scanEventName, s.progress)
	s.flush(false)
}

func (s *scanRun) flush(force bool) {
	if len(s.pending) == 0 || (!force && len(s.pending) < 64 && time.Since(s.lastBatch) < 180*time.Millisecond) {
		return
	}
	s.app.emitScan(scanResultEventName, map[string]any{"requestId": s.options.RequestID, "items": s.pending})
	s.pending = nil
	s.lastBatch = time.Now()
}

func (s *scanRun) enabled(key string) bool {
	return stringsEqualFold(s.rules[key], "true")
}

func (s *scanRun) add(r ScanResult) {
	if s.stopped() {
		return
	}
	if s.enabled("exclude_uninstallers") && isUninstallEntry(r.ExePath, r.Args) {
		return
	}
	if r.SourceType == "uwp" {
		r.Args = uwpArgs(r)
	}
	key := scanKey(r.ExePath, r.LnkPath, r.Args, r.SourceType)
	if key.path == "" {
		return
	}
	if s.enabled("enable_deduplication") {
		if s.seen[key] {
			s.progress.Merged++
			return
		}
		s.seen[key] = true
	}
	// Only mark truncation when a real additional entry has been found.
	if s.options.Limit > 0 && len(s.results) >= s.options.Limit {
		s.progress.Limited = true
		return
	}
	if category, found := s.existing.lookup(r); found {
		r.Category = category
		r.Status = "已存在"
		r.Selected = s.enabled("default_check_existing")
	} else {
		r.Category = scanCategory(r)
		r.Status = "新增"
		r.Selected = s.enabled("default_check_new")
	}
	s.results = append(s.results, r)
	s.pending = append(s.pending, r)
	s.flush(false)
}

// Parent folders like "GitHub" and "Downloads" are not evidence about
// the type of every program beneath them.
func scanCategory(row ScanResult) string {
	filename := filepath.Base(row.ExePath)
	switch strings.ToLower(filename) {
	case "calc.exe", "charmap.exe", "taskmgr.exe", "mstsc.exe", "magnify.exe", "osk.exe", "winver.exe", "regedit.exe", "regedt32.exe":
		return "系统工具"
	case "notepad.exe", "wordpad.exe":
		return "办公"
	}
	return SuggestCategory(row.Name, filename, row.SourceType)
}

func scanDirectory(input string) (string, error) {
	path := strings.Trim(strings.TrimSpace(input), `"`)
	if path == "" {
		return "", nil
	}
	if strings.ContainsAny(path, "\r\n\x00") {
		return "", errors.New("扫描目录格式不正确")
	}
	path, err := expandTargetPath(path)
	if err != nil {
		return "", fmt.Errorf("无法展开扫描目录：%w", err)
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("扫描目录格式不正确：%w", err)
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return "", errors.New("扫描目录不存在，请检查路径或重新选择")
	}
	if err != nil {
		return "", fmt.Errorf("无法访问扫描目录：%w", err)
	}
	if !info.IsDir() {
		return "", errors.New("请选择文件夹，而不是单个文件")
	}
	return path, nil
}

type ScanReport struct {
	Items    []ScanResult `json:"items"`
	Progress ScanProgress `json:"progress"`
}

func (a *App) ScanPrograms(options ScanOptions) ([]ScanResult, error) {
	report, err := a.ScanProgramsReport(options)
	if err != nil {
		return nil, err
	}
	return report.Items, nil
}

// Return final counters with the rows. WebView progress events can arrive
// later than the method result, especially for short scans.
func (a *App) ScanProgramsReport(options ScanOptions) (*ScanReport, error) {
	if !a.scanMu.TryLock() {
		return nil, errors.New("已有扫描任务正在运行")
	}
	defer a.scanMu.Unlock()
	a.scanCancelled.Store(false)
	custom, err := scanDirectory(options.CustomPath)
	if err != nil {
		return nil, err
	}
	if custom == "" && !options.IncludeStartMenu && !options.IncludeDesktop && !options.IncludeUWP {
		return nil, errors.New("请选择扫描来源或添加目录")
	}
	options.CustomPath = custom
	if err := a.ensureDB(); err != nil {
		return nil, err
	}
	existing, err := loadScanIndex(a.currentDB())
	if err != nil {
		return nil, err
	}
	rules, lists, err := a.loadScanRules()
	if err != nil {
		return nil, fmt.Errorf("读取扫描规则失败：%w", err)
	}
	s := &scanRun{app: a, options: options, rules: rules, existing: existing, seen: map[scanTarget]bool{},
		results: []ScanResult{}, progress: ScanProgress{RequestID: options.RequestID},
		runtimes: toLowerSet(lists["prog_runtimes"]), badPaths: lists["bad_path_keywords"], extensions: parseTargetExtensions(rules["target_extensions"])}
	s.blocklist, s.ignored = effectiveScanSets(rules, lists)
	if len(s.extensions) == 0 {
		s.extensions = []string{".exe"}
	}

	// An explicit folder takes precedence over an alias found in the Start menu.
	if custom != "" {
		s.report("custom", custom)
		if err := s.scanCustom(custom); err != nil {
			return nil, fmt.Errorf("读取扫描目录失败：%w", err)
		}
	}
	if options.IncludeDesktop && !s.stopped() {
		s.report("desktop", "")
		for _, dir := range desktopDirs() {
			if s.stopped() {
				break
			}
			s.scanLinksIn(dir, "desktop", false)
		}
	}
	if options.IncludeStartMenu && !s.stopped() {
		s.report("start_menu", "")
		for _, dir := range expandStartMenuRoots() {
			if s.stopped() {
				break
			}
			s.scanLinksIn(dir, "start_menu", true)
		}
	}
	if options.IncludeUWP && !s.stopped() {
		s.report("uwp", "")
		apps, err := enumerateUWPApps()
		if err != nil {
			s.progress.Warning = "读取应用商店列表失败"
		}
		for _, app := range apps {
			if s.stopped() {
				break
			}
			s.report("uwp", app.Name)
			if s.blocklist[strings.ToLower(app.AppID)+".exe"] {
				continue
			}
			s.add(ScanResult{Name: app.Name, ExePath: app.AppID, SourceType: "uwp", RootPath: "Microsoft Store"})
		}
	}

	s.flush(true)
	s.progress.Done = true
	s.progress.Cancelled = a.scanCancelled.Load()
	s.report("done", "")
	sort.SliceStable(s.results, func(i, j int) bool {
		x, y := s.results[i], s.results[j]
		if x.Status != y.Status {
			return x.Status == "新增"
		}
		if strings.EqualFold(x.Name, y.Name) {
			return sourcePriority(x.SourceType) > sourcePriority(y.SourceType)
		}
		return strings.ToLower(x.Name) < strings.ToLower(y.Name)
	})
	return &ScanReport{Items: s.results, Progress: s.progress}, nil
}

func (a *App) CancelScan() { a.scanCancelled.Store(true) }

func (a *App) ScanCandidate(name, path string) (ScanResult, error) {
	if err := a.ensureDB(); err != nil {
		return ScanResult{}, err
	}
	existing, err := loadScanIndex(a.currentDB())
	if err != nil {
		return ScanResult{}, err
	}
	result := ScanResult{Name: name, ExePath: path, SourceType: "custom", Status: "新增"}
	if category, found := existing.lookup(result); found {
		result.Status, result.Category = "已存在", category
	} else {
		result.Category = scanCategory(result)
	}
	return result, nil
}

func sourcePriority(source string) int {
	switch source {
	case "custom":
		return 4
	case "desktop":
		return 3
	case "uwp":
		return 2
	case "start_menu":
		return 1
	}
	return 0
}

// Keep COM batches short: cancellation and partial results must work even on
// a Start Menu containing hundreds of links.
const linkBatchSize = 24

func (s *scanRun) scanLinksIn(root, source string, recursive bool) {
	var links []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if s.stopped() {
			return filepath.SkipAll
		}
		if err != nil {
			if !os.IsNotExist(err) {
				s.progress.Skipped++
			}
			return nil
		}
		if d.IsDir() {
			if !recursive && path != root {
				return filepath.SkipDir
			}
			s.report(source, path)
			return nil
		}
		if strings.EqualFold(filepath.Ext(d.Name()), ".lnk") {
			links = append(links, path)
			if len(links) == linkBatchSize {
				s.addLinks(links, source)
				links = nil
			}
		}
		return nil
	})
	s.addLinks(links, source)
}

func (s *scanRun) addLinks(links []string, source string) {
	if len(links) == 0 || s.stopped() {
		return
	}
	targets, args := scanLinkTargets(links)
	for i, lnk := range links {
		if s.stopped() {
			return
		}
		s.report(source, lnk)
		target := targets[i]
		kind := source
		appID, packaged := linkAppID(target, args[i])
		switch {
		case looksLikeURL(target):
			kind = "url"
		case packaged:
			target = appID
			kind = "uwp"
		case target == "":
			s.progress.Skipped++
			continue
		case !strings.EqualFold(filepath.Ext(target), ".exe") || s.blocklist[strings.ToLower(filepath.Base(target))]:
			continue
		case filepath.IsAbs(target) && !strings.HasPrefix(target, `\\`):
			if st, err := os.Stat(target); err != nil || st.IsDir() {
				s.progress.Skipped++
				continue
			}
		}
		s.add(ScanResult{Name: strings.TrimSuffix(filepath.Base(lnk), filepath.Ext(lnk)), ExePath: target, Args: args[i], LnkPath: lnk, SourceType: kind, RootPath: filepath.Dir(lnk)})
	}
}

// Group candidates one directory at a time instead of holding the entire tree
// until traversal finishes. Do not follow directory links or junctions.
func (s *scanRun) scanCustom(root string) error {
	var visit func(string) error
	visit = func(dir string) error {
		if s.stopped() {
			return nil
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		s.report("custom", dir)
		var candidates []ScanExeInfo
		var subs, links []string
		for _, entry := range entries {
			if s.stopped() {
				return nil
			}
			name := entry.Name()
			lower := strings.ToLower(name)
			if entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
				continue
			}
			if entry.IsDir() {
				if s.ignored[lower] || strings.HasPrefix(name, ".") || (s.enabled("enable_bad_path") && isJunkPath(name, s.badPaths)) {
					continue
				}
				subs = append(subs, filepath.Join(dir, name))
				continue
			}
			ext := filepath.Ext(lower)
			if s.blocklist[lower] || s.enabled("exclude_uninstallers") && uninstallerExe.MatchString(name) {
				continue
			}
			if ext == ".lnk" && (s.options.IncludeLinks || matchesExtension(s.extensions, ext)) {
				links = append(links, filepath.Join(dir, name))
				if len(links) == linkBatchSize {
					s.addLinks(links, "custom")
					links = nil
				}
				continue
			}
			if !matchesExtension(s.extensions, ext) || s.runtimes[lower] && s.enabled("enable_prog_filter") {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				s.progress.Skipped++
				continue
			}
			size := info.Size()
			if s.enabled("enable_size_filter") {
				min, max := int64(atoiSafe(s.rules["min_kb"]))*1024, int64(atoiSafe(s.rules["max_mb"]))*1024*1024
				if size < min || (max > 0 && size > max) {
					continue
				}
			}
			full := filepath.Join(dir, name)
			item := ScanExeInfo{Path: full, Name: name, Size: size, RelPath: relPath(full, root)}
			if s.enabled("enable_smart_root") && ext == ".exe" {
				candidates = append(candidates, item)
			} else {
				s.addProgram(dir, strings.TrimSuffix(name, filepath.Ext(name)), []ScanExeInfo{item})
			}
		}
		s.addLinks(links, "custom")
		if len(candidates) > 0 && !s.stopped() {
			program := filepath.Base(dir)
			if strings.EqualFold(program, "bin") {
				program = filepath.Base(filepath.Dir(dir))
			}
			ranked := smartRankExecutables(program, candidates, dir)
			if dir == root && !hasMainExecutable(program, ranked) {
				// A selected folder may be a collection of independent portable apps.
				for _, item := range candidates {
					if s.stopped() {
						break
					}
					s.addProgram(dir, strings.TrimSuffix(item.Name, filepath.Ext(item.Name)), []ScanExeInfo{item})
				}
			} else {
				s.addProgram(dir, program, ranked)
			}
		}
		for _, sub := range subs {
			if s.stopped() {
				break
			}
			if err := visit(sub); err != nil {
				s.progress.Skipped++
			}
		}
		return nil
	}
	return visit(root)
}

func (s *scanRun) addProgram(dir, name string, items []ScanExeInfo) {
	chosen := items[0].Path
	// Only use a previous choice if it is still among this scan's candidates.
	if previous := s.options.PreferredExes[dir]; previous != "" {
		for _, item := range items {
			if strings.EqualFold(item.Path, previous) {
				chosen = item.Path
				break
			}
		}
	}
	s.add(ScanResult{Name: name, ExePath: chosen, SourceType: "custom", RootPath: dir,
		CanIgnoreDir: dir != s.options.CustomPath, AllExes: items, SelectedExes: []string{chosen}})
}
