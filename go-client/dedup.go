package main

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
)

type DuplicateItem struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	ExePath    string `json:"exePath"`
	LnkPath    string `json:"lnkPath"`
	SourceType string `json:"sourceType"`
	Category   string `json:"category"`
	RunCount   int    `json:"runCount"`
	Score      int    `json:"score"`
	Keep       bool   `json:"keep"`
}

type DuplicateGroup struct {
	Key    string          `json:"key"`
	Items  []DuplicateItem `json:"items"`
	Reason string          `json:"reason"`
}

type DedupResult struct {
	Groups []DuplicateGroup `json:"groups"`
	Total  int              `json:"total"`
}

func (a *App) AnalyzeDuplicates(threshold float64) (DedupResult, error) {
	if threshold <= 0 || threshold > 1 {
		threshold = 0.6
	}
	shortcuts, err := a.ListShortcuts(ShortcutFilter{SortBy: "name"})
	if err != nil {
		return DedupResult{}, err
	}
	// 系统命令（关机 / 取消关机、各个设置页）名字天然相近，但谁都不多余，不进重复项分析。
	shortcuts = withoutSystemCommands(shortcuts)
	items := make([]DuplicateItem, 0, len(shortcuts))
	for _, s := range shortcuts {
		items = append(items, DuplicateItem{
			ID:         s.ID,
			Name:       s.Name,
			ExePath:    s.ExePath,
			LnkPath:    s.LnkPath,
			SourceType: s.SourceType,
			Category:   s.Category,
			RunCount:   s.RunCount,
			Score:      duplicateScore(s),
		})
	}

	groups := exactDuplicateGroups(items)
	used := map[int64]bool{}
	for _, group := range groups {
		for _, item := range group.Items {
			used[item.ID] = true
		}
	}

	for i := 0; i < len(items); i++ {
		if used[items[i].ID] {
			continue
		}
		group := []DuplicateItem{items[i]}
		for j := i + 1; j < len(items); j++ {
			if used[items[j].ID] {
				continue
			}
			if looksSimilar(items[i], items[j], threshold) {
				group = append(group, items[j])
				used[items[j].ID] = true
			}
		}
		if len(group) > 1 {
			groups = append(groups, markKeeper(DuplicateGroup{
				Key:    strings.ToLower(items[i].Name),
				Items:  group,
				Reason: "名称相近",
			}))
		}
	}

	sort.SliceStable(groups, func(i, j int) bool {
		return strings.ToLower(groups[i].Key) < strings.ToLower(groups[j].Key)
	})
	total := 0
	for _, group := range groups {
		total += len(group.Items)
	}
	return DedupResult{Groups: groups, Total: total}, nil
}

// RemoveDuplicateShortcuts 清理重复项：与 DeleteShortcut 一致走软删除，清理后同样可以撤销。
func (a *App) RemoveDuplicateShortcuts(ids []int64) (int, error) {
	return a.BatchDeleteShortcuts(ids)
}

func exactDuplicateGroups(items []DuplicateItem) []DuplicateGroup {
	byName := map[string][]DuplicateItem{}
	byTarget := map[string][]DuplicateItem{}
	for _, item := range items {
		nameKey := normalizeText(item.Name)
		targetKey := normalizeTarget(firstNonEmpty(item.ExePath, item.LnkPath))
		if nameKey != "" {
			byName[nameKey] = append(byName[nameKey], item)
		}
		if targetKey != "" {
			byTarget[targetKey] = append(byTarget[targetKey], item)
		}
	}
	groups := []DuplicateGroup{}
	seen := map[int64]bool{}
	for key, group := range byTarget {
		if len(group) > 1 {
			groups = append(groups, markKeeper(DuplicateGroup{Key: key, Items: group, Reason: "目标路径相同"}))
			for _, item := range group {
				seen[item.ID] = true
			}
		}
	}
	for key, group := range byName {
		filtered := []DuplicateItem{}
		for _, item := range group {
			if !seen[item.ID] {
				filtered = append(filtered, item)
			}
		}
		if len(filtered) > 1 {
			groups = append(groups, markKeeper(DuplicateGroup{Key: key, Items: filtered, Reason: "名称相同"}))
		}
	}
	return groups
}

func markKeeper(group DuplicateGroup) DuplicateGroup {
	sort.SliceStable(group.Items, func(i, j int) bool {
		if group.Items[i].Score != group.Items[j].Score {
			return group.Items[i].Score > group.Items[j].Score
		}
		return group.Items[i].RunCount > group.Items[j].RunCount
	})
	for i := range group.Items {
		group.Items[i].Keep = i == 0
	}
	return group
}

func duplicateScore(s Shortcut) int {
	score := s.RunCount
	switch s.SourceType {
	case "custom":
		score += 30
	case "uwp":
		score += 20
	case "start_menu":
		score += 10
	}
	if s.LnkPath != "" {
		score += 5
	}
	if s.Category != "" && s.Category != defaultCategory {
		score += 5
	}
	return score
}

var (
	// 名字里的数字：版本号（2025.2.4、v3.11）、年份、位数（64、x64、x86）都算，按出现的先后记下来。
	duplicateNumberPattern = regexp.MustCompile(`(?i)\b[vx]?\d+(?:\.\d+)*\b`)
	// 带点的版本号：拆词之前先去掉，Clion 2025.2.4 和 CLion 的词才对得上。
	duplicateVersionPattern = regexp.MustCompile(`(?i)\bv?\d+(?:\.\d+)+\b`)
	// 名字拆成词：字母和数字连写一串（x64、1Password、VS2015）算一个词，汉字连写算一个词，"+"也算
	// （Notepad++ 和 Notepad 不是一回事），别的符号只当分隔符。
	duplicateTokenPattern = regexp.MustCompile(`\++|[\p{Latin}\p{N}]+|[\p{Han}]+|[\p{L}\p{N}]+`)
	// duplicateGenericStems 是一大堆快捷方式共用的主程序文件名：主程序同名说明不了它们是同一个程序。
	duplicateGenericStems = map[string]bool{
		"setup": true, "install": true, "uninstall": true, "unins000": true, "update": true, "updater": true,
		"launcher": true, "start": true, "run": true, "app": true, "application": true, "bin": true, "helper": true,
		"rundll32": true, "control": true, "explorer": true, "cmd": true, "powershell": true, "pwsh": true,
		"mshta": true, "wscript": true, "cscript": true, "javaw": true, "java": true, "pythonw": true, "python": true, "node": true,
		"scenario": true, "shell": true, "dashboard": true, "service": true, "agent": true,
	}
)

// looksSimilar 判断两条快捷方式像不像「同一个程序的两个入口」。宁可漏报也不能误报：分析出来的每一组
// 默认都是勾着待清理的，把两个不同的程序说成重复，一点「清理」就少一个启动入口。
//
// 只认三种情况：
//   - 名字去掉版本号之后一模一样（Clion 2025.2.4 和 CLion）；
//   - 指向同一个主程序，并且一个名字是另一个的一部分（Chrome 和 Google Chrome），或者有共同的词
//     （VS Code 和 Visual Studio Code，都是 Code.exe）；
//   - 同样多的词里只差一个，而那两个词只差一两个字母（打错的字）。
//
// 前两种都得先过「数字对得上」这一关：Python 3.11 和 Python 3.9、AutoCAD 2023 和 2024、64 位和 32 位，
// 名字只差在数字上，那是同一个软件的不同版本，装了的人两个都要。
//
// 以前是拿整串名字算编辑距离、再看子串：password 里有 word，所以 1Password 和 Word 算重复；
// 同版本的 JetBrains 全家桶共享 2025.2.4，CLion 和 GoLand 也算重复。threshold（0.1～1）现在只管
// 最后一种情况里那两个词可以差多少：默认 0.6 时要相像到 0.8，拉到 1.0 就只认一模一样的。
func looksSimilar(a, b DuplicateItem, threshold float64) bool {
	tokensA, tokensB := duplicateTokens(a.Name), duplicateTokens(b.Name)
	if len(tokensA) == 0 || len(tokensB) == 0 {
		return false
	}
	if compatibleNumbers(a.Name, b.Name) {
		if slices.Equal(tokensA, tokensB) {
			return true
		}
		if sameProgramStem(a, b) {
			if shorter, ok := containsSequence(tokensA, tokensB); ok && (len(shorter) >= 2 || len(strings.Join(shorter, "")) >= 6) {
				return true
			}
			if sharesToken(tokensA, tokensB) {
				return true
			}
		}
	}
	return typoVariant(tokensA, tokensB, threshold)
}

// compatibleNumbers 报告两个名字里的数字对不对得上：一边有的数字，另一边也得都有。多出来的数字只能出现在
// 其中一边（Chrome 和 Chrome 118 是同一个程序的两个入口）；两边各有对方没有的数字就是不同的版本。
func compatibleNumbers(nameA, nameB string) bool {
	numbersA, numbersB := nameNumbers(nameA), nameNumbers(nameB)
	return numbersCover(numbersA, numbersB) || numbersCover(numbersB, numbersA)
}

func nameNumbers(name string) []string {
	numbers := []string{}
	for _, number := range duplicateNumberPattern.FindAllString(name, -1) {
		numbers = append(numbers, strings.ToLower(number))
	}
	return numbers
}

// numbersCover 报告 small 里的数字 big 是不是都有（同一个数字出现几次也算）。
func numbersCover(small, big []string) bool {
	counts := map[string]int{}
	for _, number := range big {
		counts[number] += 1
	}
	for _, number := range small {
		if counts[number] == 0 {
			return false
		}
		counts[number] -= 1
	}
	return true
}

// duplicateTokens 把显示名拆成词：去掉带点的版本号，英文不分大小写。
func duplicateTokens(name string) []string {
	tokens := []string{}
	for _, token := range duplicateTokenPattern.FindAllString(duplicateVersionPattern.ReplaceAllString(name, " "), -1) {
		tokens = append(tokens, strings.ToLower(token))
	}
	return tokens
}

// containsSequence 报告 tokens 是不是包含 other 这一串连续的词；包含时把较短的那一串返回出去。
func containsSequence(tokens, other []string) ([]string, bool) {
	longer, shorter := tokens, other
	if len(shorter) > len(longer) {
		longer, shorter = other, tokens
	}
	if len(shorter) == 0 || len(shorter) >= len(longer) {
		return nil, false
	}
	for start := 0; start+len(shorter) <= len(longer); start++ {
		if slices.Equal(longer[start:start+len(shorter)], shorter) {
			return shorter, true
		}
	}
	return nil, false
}

func sharesToken(tokensA, tokensB []string) bool {
	for _, token := range tokensA {
		if slices.Contains(tokensB, token) {
			return true
		}
	}
	return false
}

// typoVariant 报告两串词是不是「同样多的词里只差一个，而那两个词只差一两个字母」。
// 只有一个词的名字（telegram 和 telegran）要求更长、更像：短名字之间碰巧像的太多了（codex 和 comet）。
func typoVariant(tokensA, tokensB []string, threshold float64) bool {
	if len(tokensA) != len(tokensB) {
		return false
	}
	// 默认阈值 0.6：那两个词要相像到 0.8（六个字母里错一个）。
	need := math.Max(0.6, math.Min(threshold+0.2, 1))
	if len(tokensA) == 1 {
		return len(tokensA[0]) >= 6 && len(tokensB[0]) >= 6 && similarityRatio(tokensA[0], tokensB[0]) >= math.Max(need, 0.85)
	}
	differences := 0
	for i, token := range tokensA {
		if token == tokensB[i] {
			continue
		}
		if similarityRatio(token, tokensB[i]) < need {
			return false
		}
		differences += 1
	}
	return differences == 1
}

// sameProgramStem 报告两条快捷方式是不是指向同名的主程序文件（chrome.exe 和 chrome.exe，哪怕装在不同目录）。
// 主程序文件名是大家共用的那种（setup.exe、rundll32.exe）、或者短得说明不了问题（qq.exe）时不算；
// 扩展名不同也不算（appverif.exe 是工具，appverif.chm 是它的帮助文件）。
func sameProgramStem(a, b DuplicateItem) bool {
	stemA, stemB := programStem(a), programStem(b)
	if stemA == "" || stemA != stemB {
		return false
	}
	extA, extB := windowsPathExt(firstNonEmpty(a.ExePath, a.LnkPath)), windowsPathExt(firstNonEmpty(b.ExePath, b.LnkPath))
	return strings.EqualFold(extA, extB)
}

// windowsPathBase 取路径最后一段，两种分隔符都认：快捷方式库里存的多是 Windows 路径，而测试在 Linux 上跑，
// filepath.Base 在那边不把反斜杠当分隔符，整条路径会被当成文件名。
func windowsPathBase(path string) string {
	if at := strings.LastIndexAny(path, `/\`); at >= 0 {
		return path[at+1:]
	}
	return path
}

// windowsPathExt 取扩展名（带点），规则同 windowsPathBase。
func windowsPathExt(path string) string {
	base := windowsPathBase(path)
	if at := strings.LastIndex(base, "."); at > 0 {
		return base[at:]
	}
	return ""
}

func programStem(item DuplicateItem) string {
	base := windowsPathBase(firstNonEmpty(item.ExePath, item.LnkPath))
	stem := strings.ToLower(strings.TrimSuffix(base, windowsPathExt(base)))
	if len(stem) < 4 || duplicateGenericStems[stem] {
		return ""
	}
	return stem
}

func similarityRatio(a, b string) float64 {
	if a == b {
		return 1
	}
	if a == "" || b == "" {
		return 0
	}
	distance := levenshtein(a, b)
	maxLen := math.Max(float64(len([]rune(a))), float64(len([]rune(b))))
	return 1 - float64(distance)/maxLen
}

func levenshtein(a, b string) int {
	ar := []rune(a)
	br := []rune(b)
	prev := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i, ca := range ar {
		current := make([]int, len(br)+1)
		current[0] = i + 1
		for j, cb := range br {
			cost := 0
			if ca != cb {
				cost = 1
			}
			current[j+1] = minInt(current[j]+1, prev[j+1]+1, prev[j]+cost)
		}
		prev = current
	}
	return prev[len(br)]
}

func minInt(values ...int) int {
	best := values[0]
	for _, value := range values[1:] {
		if value < best {
			best = value
		}
	}
	return best
}

func normalizeText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer(" ", "", "-", "", "_", "", ".", "", "(", "", ")", "")
	return replacer.Replace(value)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
