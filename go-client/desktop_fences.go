package main

// 桌面格子：把桌面上的图标按类型归进几个带标题的格子里，格子画在壁纸上面、图标下面（像 Fences 那样）。
// 这个文件是和平台无关的部分：图标怎么分类、格子怎么排、格子的位置怎么记。
// 读、挪桌面的图标和把格子画出来在各平台自己的文件里（Windows：desktop_fence_windows.go）。

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DesktopIcon 是桌面上的一个图标；位置是桌面列表视图的坐标（像素）。
type DesktopIcon struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	// Kind 是图标所属的格子：shortcut 快捷方式、folder 文件夹、file 文件、system 系统图标（此电脑、回收站这类）。
	Kind string `json:"kind"`
}

// FenceBox 是画在桌面上的一个格子（像素，桌面列表视图的坐标）。
type FenceBox struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Count int    `json:"count"`
	Cols  int    `json:"cols"`
}

// FenceMove 是一次挪动：把序号 Index 的图标挪到 (X, Y)。
type FenceMove struct {
	Index int
	X, Y  int
}

// FenceBoxSpec 是一个格子按「从第几列、第几行的格子起，几列宽、几行高」记下的位置，
// 不带像素：分辨率、缩放变了照着它重新算像素就行。
type FenceBoxSpec struct {
	Kind string `json:"kind"`
	Col  int    `json:"col"`
	Row  int    `json:"row"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

// FenceLayout 是一次排版的结果：要画的格子、每个图标的目标位置，和记下格子位置的规格。
type FenceLayout struct {
	Boxes []FenceBox
	Moves []FenceMove
	Specs []FenceBoxSpec
}

// fenceKinds 是格子的种类和标题；顺序就是桌面上的排列顺序。
var fenceKinds = []struct{ Kind, Title string }{
	{"shortcut", "快捷方式"},
	{"folder", "文件夹"},
	{"file", "文件"},
	{"system", "系统"},
}

func fenceKindTitle(kind string) string {
	for _, entry := range fenceKinds {
		if entry.Kind == kind {
			return entry.Title
		}
	}
	return kind
}

// 桌面格子的设置项的默认值；实际值在 config.ini 的 [Settings] 里。
const (
	defaultFenceEnabled = "false"
	defaultFenceColumns = "5"
	defaultFenceBoxes   = ""
	// defaultFenceColumns 是没设过时每个格子最多排几列。
	defaultFenceColumnsInt = 5
)

// FenceGrid 是桌面图标网格的量法（都是像素）：格子的宽高、第一个格子的位置、可以摆放的范围、
// 以及要给任务栏让出的底边。
type FenceGrid struct {
	SpacingX int `json:"spacingX"`
	SpacingY int `json:"spacingY"`
	OriginX  int `json:"originX"`
	OriginY  int `json:"originY"`
	Width    int `json:"width"`
	Height   int `json:"height"`
}

const (
	// 下面几个尺寸是 100% 缩放时的像素数，排版时按图标格子的大小等比放大。
	fencePadX      = 10 // 格子边框离最外面一列图标的距离
	fencePadBottom = 8  // 格子底边离最后一行图标的距离
	fencePadTop    = 2  // 标题栏和第一行图标之间的距离
	fenceHeaderPX  = 26 // 标题栏的高度
	fenceBaseCell  = 76 // 100% 缩放时图标格子的宽度
	fenceMinColumn = 2
	fenceMaxColumn = 10
)

// fenceScale 是当前的缩放倍数：按图标格子的宽度算。
func fenceScale(grid FenceGrid) float64 {
	if grid.SpacingX <= 0 {
		return 1
	}
	return float64(grid.SpacingX) / fenceBaseCell
}

// normalizeFenceColumns 把「每个格子最多几列」收进合理的范围。
func normalizeFenceColumns(columns int) int {
	if columns < fenceMinColumn {
		return fenceMinColumn
	}
	if columns > fenceMaxColumn {
		return fenceMaxColumn
	}
	return columns
}

// desktopIconKinds 把桌面目录（用户的桌面、公共桌面）里的每一项映射到格子的种类，键是显示名的小写
// （带扩展名和不带的都记）。
func desktopIconKinds(desktopDirs []string) map[string]string {
	kinds := map[string]string{}
	for _, dir := range desktopDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			kind := ""
			switch ext := strings.ToLower(filepath.Ext(name)); {
			case ext == ".lnk" || ext == ".url":
				kind = "shortcut"
			case entry.IsDir():
				kind = "folder"
			case strings.HasPrefix(name, "."):
				continue
			default:
				kind = "file"
			}
			addKind(kinds, name, kind)
			if ext := filepath.Ext(name); ext != "" {
				addKind(kinds, strings.TrimSuffix(name, ext), kind)
			}
		}
	}
	return kinds
}

func addKind(kinds map[string]string, name, kind string) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return
	}
	// 同名时以先记下的为准（用户桌面的优先于公共桌面，带扩展名的优先于不带的）。
	if _, exists := kinds[key]; !exists {
		kinds[key] = kind
	}
}

// classifyDesktopIcons 给每个图标填上种类：在桌面目录里找得到它就是那类文件，找不到的是系统图标。
func classifyDesktopIcons(icons []DesktopIcon, kinds map[string]string) {
	for i := range icons {
		kind, known := kinds[strings.ToLower(strings.TrimSpace(icons[i].Name))]
		if !known {
			kind = "system"
		}
		icons[i].Kind = kind
	}
}

// fenceGridOrigin 从现有图标的位置量出网格的第一个格子在哪儿：所有图标的位置对格子大小取余，余数就是原点。
// 一个图标都没有时是 (0, 0)。
func fenceGridOrigin(icons []DesktopIcon, spacingX, spacingY int) (int, int) {
	xs, ys := map[int]int{}, map[int]int{}
	for _, icon := range icons {
		if icon.X < 0 || icon.Y < 0 {
			continue
		}
		xs[icon.X%spacingX] += 1
		ys[icon.Y%spacingY] += 1
	}
	return mostCommonKey(xs), mostCommonKey(ys)
}

func mostCommonKey(counts map[int]int) int {
	best, bestCount := 0, -1
	keys := make([]int, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Ints(keys)
	for _, key := range keys {
		if counts[key] > bestCount {
			best, bestCount = key, counts[key]
		}
	}
	return best
}

// layoutDesktopFences 把分好类的图标排进格子，从左上角起一格一格排下去：同一种图标一个格子，
// 格子先竖着摞，摞到放不下再在右边另起一组。格子里的图标先横后竖。
// 返回的 Moves 里是每个图标的目标位置（已经落在网格上）。
func layoutDesktopFences(icons []DesktopIcon, grid FenceGrid, columns int) FenceLayout {
	columns = normalizeFenceColumns(columns)
	scale := fenceScale(grid)
	header := int(math.Round(fenceHeaderPX * scale))
	padTop := int(math.Round(fencePadTop * scale))
	// 第一行的格子上面要放得下标题栏；放不下就从第二行起。
	rowStart := 0
	if grid.OriginY < header+padTop {
		rowStart = 1
	}
	maxRows := (grid.Height - grid.OriginY) / grid.SpacingY
	if maxRows > 0 {
		maxRows -= rowStart
	}
	if maxRows < 1 {
		maxRows = 1
	}
	cellX := func(col int) int { return grid.OriginX + col*grid.SpacingX }
	cellY := func(row int) int { return grid.OriginY + row*grid.SpacingY }

	layout := FenceLayout{Boxes: []FenceBox{}, Moves: []FenceMove{}, Specs: []FenceBoxSpec{}}
	groupCol, groupWidth, rowCursor := 0, 0, rowStart
	for _, kind := range fenceKinds {
		members := iconsOfKind(icons, kind.Kind)
		if len(members) == 0 {
			continue
		}
		cols := fenceBoxColumns(len(members), maxRows, columns)
		rows := (len(members) + cols - 1) / cols
		if rowCursor > rowStart && rowCursor+rows > rowStart+maxRows {
			// 这一组摞不下了：右边另起一组。
			groupCol += groupWidth + 1
			groupWidth, rowCursor = 0, rowStart
		}
		boxRow := rowCursor
		for i, icon := range members {
			col, row := groupCol+i%cols, boxRow+i/cols
			layout.Moves = append(layout.Moves, FenceMove{Index: icon.Index, X: cellX(col), Y: cellY(row)})
		}
		spec := FenceBoxSpec{Kind: kind.Kind, Col: groupCol, Row: boxRow, Cols: cols, Rows: rows}
		layout.Specs = append(layout.Specs, spec)
		layout.Boxes = append(layout.Boxes, spec.Box(grid, len(members)))
		rowCursor += rows + 1
		if cols > groupWidth {
			groupWidth = cols
		}
	}
	return layout
}

// iconsOfKind 取出某一类的图标，按阅读顺序排（先上后下、先左后右），同一个位置按名称。
func iconsOfKind(icons []DesktopIcon, kind string) []DesktopIcon {
	members := []DesktopIcon{}
	for _, icon := range icons {
		if icon.Kind == kind {
			members = append(members, icon)
		}
	}
	sort.SliceStable(members, func(i, j int) bool {
		if members[i].Y != members[j].Y {
			return members[i].Y < members[j].Y
		}
		if members[i].X != members[j].X {
			return members[i].X < members[j].X
		}
		return members[i].Name < members[j].Name
	})
	return members
}

// fenceBoxColumns 决定一个格子排几列：想用到允许的宽度（但不超过图标数）；
// 要装下高度至少得有 needed 那么多列，宁可超过「最多几列」也不能让图标掉出屏幕。
func fenceBoxColumns(count, maxRows, columns int) int {
	if count <= 1 {
		return max(count, 1)
	}
	needed := (count + maxRows - 1) / maxRows
	cols := min(columns, count)
	return max(cols, needed)
}

// floorDiv 是向下取整的除法（Go 的整数除法是向零取整）。
func floorDiv(a, b int) int {
	if b == 0 {
		return 0
	}
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q -= 1
	}
	return q
}

// isFenceKind 报告 kind 是不是一种格子。
func isFenceKind(kind string) bool {
	return kind == "shortcut" || kind == "folder" || kind == "file" || kind == "system"
}

// Box 把规格换算成像素位置的格子：标题栏在图标上面，四周留边。count 是格子里的图标数。
func (s FenceBoxSpec) Box(grid FenceGrid, count int) FenceBox {
	scale := fenceScale(grid)
	padX := int(math.Round(fencePadX * scale))
	padBottom := int(math.Round(fencePadBottom * scale))
	padTop := int(math.Round(fencePadTop * scale))
	header := int(math.Round(fenceHeaderPX * scale))
	left := grid.OriginX + s.Col*grid.SpacingX
	top := grid.OriginY + s.Row*grid.SpacingY
	return FenceBox{
		Kind:  s.Kind,
		Title: fenceKindTitle(s.Kind),
		X:     left - padX,
		Y:     top - header - padTop,
		W:     s.Cols*grid.SpacingX + 2*padX,
		H:     s.Rows*grid.SpacingY + header + padTop + padBottom,
		Count: count,
		Cols:  s.Cols,
	}
}

// Contains 报告图标在不在这个格子里：按图标左上角落在网格的哪一格算。
func (s FenceBoxSpec) Contains(icon DesktopIcon, grid FenceGrid) bool {
	col := floorDiv(icon.X-grid.OriginX, grid.SpacingX)
	row := floorDiv(icon.Y-grid.OriginY, grid.SpacingY)
	return col >= s.Col && col < s.Col+s.Cols && row >= s.Row && row < s.Row+s.Rows
}

// countFenceIcons 数出每个格子里现在各有几个图标。图标不在任何格子里就不算。
func countFenceIcons(specs []FenceBoxSpec, icons []DesktopIcon, grid FenceGrid) []int {
	counts := make([]int, len(specs))
	for _, icon := range icons {
		for i, spec := range specs {
			if spec.Contains(icon, grid) {
				counts[i] += 1
				break
			}
		}
	}
	return counts
}

// encodeFenceBoxSpecs 把格子的规格写成一行 JSON 存进配置。
func encodeFenceBoxSpecs(specs []FenceBoxSpec) string {
	if len(specs) == 0 {
		return ""
	}
	data, err := json.Marshal(specs)
	if err != nil {
		return ""
	}
	return string(data)
}

// parseFenceBoxSpecs 读回格子的规格；写得不对的当没有。
func parseFenceBoxSpecs(text string) []FenceBoxSpec {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var specs []FenceBoxSpec
	if err := json.Unmarshal([]byte(text), &specs); err != nil {
		return nil
	}
	valid := specs[:0]
	for _, spec := range specs {
		if !isFenceKind(spec.Kind) {
			continue
		}
		if spec.Cols > 0 && spec.Rows > 0 && spec.Col >= 0 && spec.Row >= 0 {
			valid = append(valid, spec)
		}
	}
	return valid
}

// DesktopIconLayout 是整理之前桌面图标的位置，用来撤销整理。
type DesktopIconLayout struct {
	SavedAt string        `json:"savedAt"`
	Icons   []DesktopIcon `json:"icons"`
}

// DesktopFenceState 是桌面页要看的现状。除了开没开、各有几个图标，还带着桌面的量法和每个图标此刻的位置：
// 界面照着它们画一张缩略的桌面（格子在哪儿、图标在哪儿、哪几个掉在格子外），不用用户收起窗口去看真的桌面。
type DesktopFenceState struct {
	Supported   bool           `json:"supported"`
	Enabled     bool           `json:"enabled"`
	Columns     int            `json:"columns"`
	IconCount   int            `json:"iconCount"`
	AutoArrange bool           `json:"autoArrange"`
	Kinds       map[string]int `json:"kinds"`
	Boxes       []FenceBox     `json:"boxes"`
	HasLayout   bool           `json:"hasLayout"`
	HasBackup   bool           `json:"hasBackup"`
	BackupAt    string         `json:"backupAt"`
	Stray       int            `json:"stray"` // 整理过之后，不在自己那个格子里的图标有几个（整理之后才存到桌面上的、被手动拖出去的）
	Grid        FenceGrid      `json:"grid"`
	Icons       []DesktopIcon  `json:"icons"`
	// Plan 是还没整理过时「整理之后会是什么样」：按现在的列数排出来的格子（只是算出来给界面画预览，没挪任何图标）。
	Plan        []FenceBox    `json:"plan"`
	PlanIcons   []DesktopIcon `json:"planIcons"`
	PlanWidgets []FenceWidget `json:"planWidgets"`
	// 小组件的位置、设置和当前数据。
	Widgets         []FenceWidget         `json:"widgets"`
	WidgetSettings  DesktopWidgetSettings `json:"widgetSettings"`
	WidgetWeather   *WeatherSnapshot      `json:"widgetWeather"`
	WidgetBluetooth *BluetoothSnapshot    `json:"widgetBluetooth,omitempty"`
	Panels          DesktopPanelSettings  `json:"panels"`
	PanelCounts     map[string]int        `json:"panelCounts"`
	PanelErrors     map[string]string     `json:"panelErrors"`
	Error           string                `json:"error"`
}

// countFenceStrays 数出有几个图标不在自己那个格子里：不在任何格子里，或者待在别的种类的格子里。
func countFenceStrays(specs []FenceBoxSpec, icons []DesktopIcon, grid FenceGrid) int {
	stray := 0
	for _, icon := range icons {
		home := false
		for _, spec := range specs {
			if spec.Contains(icon, grid) {
				home = spec.Kind == icon.Kind
				break
			}
		}
		if !home {
			stray += 1
		}
	}
	return stray
}

const fenceProgressEvent = "fence:progress"

// fenceProgress 是整理 / 恢复过程中推给界面的进度。
type fenceProgress struct {
	Stage string `json:"stage"` // "organize"（整理）或 "restore"（恢复）
	Done  int    `json:"done"`  // 已经走完的步数
	Total int    `json:"total"` // 一共几步
}

// DesktopFenceReport 是一次「整理桌面图标」的结果。
type DesktopFenceReport struct {
	Moved   int            `json:"moved"`
	Boxes   int            `json:"boxes"`
	Counts  map[string]int `json:"counts"`
	Columns int            `json:"columns"`
}

// FencePlan 是整理（或恢复）时真正执行的挪动顺序。
//
// 桌面有个规矩：图标落进别的图标占着的位置时，桌面会顺着它自己的排列顺序把后面的图标往后推
// （真机上实测：挪一个图标到被占的格子上，后面 99 个图标各被推了一格）。所以每一步都必须落在当时空着的位置上。
type FencePlan struct {
	Moves []FenceMove // 按顺序执行；一个图标可能出现两次：先挪到临时格子让路，最后再挪到目标
	// Detours 是借道临时格子的次数；Forced 是实在排不开、只能硬挪的次数（会挤动别的图标）。
	Detours int
	Forced  int
}

// planFenceMoves 给挪动排一个不挤别人的顺序：目标位置当时空着的先挪，挪走一个就空出一个位置；
// 剩下的互相占着对方要去的位置（排成一圈）时，先把其中一个挪到旁边空着的临时格子上，把圈打开。
// moves 里已经到位的图标不用挪。
func planFenceMoves(icons []DesktopIcon, moves []FenceMove, grid FenceGrid) FencePlan {
	plan := FencePlan{Moves: []FenceMove{}}
	target := make(map[int]FenceMove, len(moves))
	awaiting := []FenceMove{}
	for _, move := range moves {
		target[move.Index] = move
		awaiting = append(awaiting, move)
	}
	if grid.SpacingX <= 0 || grid.SpacingY <= 0 {
		// 不知道格子多大，没法判断位置空不空：照原样挪。
		plan.Moves = append(plan.Moves, awaiting...)
		plan.Forced = len(awaiting)
		return plan
	}
	// where 是每个图标此刻的位置，排顺序的过程中跟着变。
	where := make(map[int]FenceMove, len(icons))
	for _, icon := range icons {
		where[icon.Index] = FenceMove{Index: icon.Index, X: icon.X, Y: icon.Y}
	}
	pending := []FenceMove{}
	for _, move := range awaiting {
		if at, ok := where[move.Index]; !ok || at.X != move.X || at.Y != move.Y {
			pending = append(pending, move)
		}
	}
	awaiting = pending
	// clear 报告 (x,y) 这个位置现在能不能落：还有图标要挪、此刻正占着它，就不能落。
	clear := func(index, x, y int) bool {
		for _, other := range awaiting {
			if other.Index == index {
				continue
			}
			at := where[other.Index]
			if fenceRectsOverlap(x, y, grid.SpacingX, grid.SpacingY, at.X, at.Y, grid.SpacingX, grid.SpacingY) {
				return false
			}
		}
		return true
	}
	detoured := map[int]bool{}
	for len(awaiting) > 0 {
		still := []FenceMove{}
		progress := false
		for _, move := range awaiting {
			if clear(move.Index, move.X, move.Y) {
				plan.Moves = append(plan.Moves, move)
				where[move.Index] = move
				progress = true
				continue
			}
			still = append(still, move)
		}
		awaiting = still
		if len(awaiting) == 0 {
			break
		}
		if progress {
			// 这一轮挪动过了，空出了位置：回头再看一遍剩下的。
			continue
		}
		// 剩下的每一个都被别的还要挪的图标挡着。挑一个还没让过路的挪到临时格子上去。
		opener := awaiting[0]
		for _, move := range awaiting {
			if !detoured[move.Index] {
				opener = move
				break
			}
		}
		if !detoured[opener.Index] {
			if x, y, ok := fenceScratchCell(opener.Index, where, target, grid); ok {
				plan.Moves = append(plan.Moves, FenceMove{Index: opener.Index, X: x, Y: y})
				where[opener.Index] = FenceMove{Index: opener.Index, X: x, Y: y}
				detoured[opener.Index] = true
				plan.Detours += 1
				continue
			}
		}
		// 连临时格子都找不出来（桌面上已经没有空位）：只能硬挪这一个，把圈打开。
		plan.Moves = append(plan.Moves, opener)
		where[opener.Index] = opener
		plan.Forced += 1
		kept := []FenceMove{}
		for _, move := range awaiting {
			if move.Index != opener.Index {
				kept = append(kept, move)
			}
		}
		awaiting = kept
	}
	return plan
}

// parkFenceBlockers 给「挡路」的图标排挪开的位置，返回这些挪动；把它们接在 moves 后面再交给 planFenceMoves。
//
// 恢复时只有备份里有的图标要动；整理之后才存到桌面上的文件不在备份里，本来哪儿也不去。可它要是正好压在
// 某个图标原来的位置上，planFenceMoves 会判定那个位置空着（它只看还要动的图标），把图标硬挪到它身上——
// 桌面上排在它后面的一串图标都会被挤走。所以先给这样的图标找离它最近的空格子挪开。
func parkFenceBlockers(icons []DesktopIcon, moves []FenceMove, grid FenceGrid) []FenceMove {
	if grid.SpacingX <= 0 || grid.SpacingY <= 0 {
		return nil
	}
	where := make(map[int]FenceMove, len(icons))
	for _, icon := range icons {
		where[icon.Index] = FenceMove{Index: icon.Index, X: icon.X, Y: icon.Y}
	}
	target := make(map[int]FenceMove, len(moves))
	moving := map[int]bool{}
	goals := []FenceMove{}
	for _, move := range moves {
		target[move.Index] = move
		if at := where[move.Index]; at.X != move.X || at.Y != move.Y {
			moving[move.Index] = true
			goals = append(goals, move)
		}
	}
	if len(goals) == 0 {
		return nil
	}
	parked := []FenceMove{}
	for _, icon := range icons {
		if moving[icon.Index] {
			continue
		}
		at := where[icon.Index]
		blocks := false
		for _, goal := range goals {
			if fenceRectsOverlap(goal.X, goal.Y, grid.SpacingX, grid.SpacingY, at.X, at.Y, grid.SpacingX, grid.SpacingY) {
				blocks = true
				break
			}
		}
		if !blocks {
			continue
		}
		if x, y, ok := fenceParkCell(icon.Index, where, target, grid); ok {
			park := FenceMove{Index: icon.Index, X: x, Y: y}
			parked = append(parked, park)
			where[icon.Index], target[icon.Index] = park, park
		}
	}
	return parked
}

// fenceParkCell 从 icon 现在的位置一圈一圈往外找空格子：没有图标占着，也不是任何图标要去的位置。
func fenceParkCell(index int, where, target map[int]FenceMove, grid FenceGrid) (int, int, bool) {
	free := func(x, y int) bool {
		if x < 0 || y < 0 || (grid.Width > 0 && x+grid.SpacingX > grid.Width) || (grid.Height > 0 && y+grid.SpacingY > grid.Height) {
			return false
		}
		for id, at := range where {
			if id != index && fenceRectsOverlap(x, y, grid.SpacingX, grid.SpacingY, at.X, at.Y, grid.SpacingX, grid.SpacingY) {
				return false
			}
		}
		for _, at := range target {
			if fenceRectsOverlap(x, y, grid.SpacingX, grid.SpacingY, at.X, at.Y, grid.SpacingX, grid.SpacingY) {
				return false
			}
		}
		return true
	}
	start, ok := where[index]
	if !ok {
		return 0, 0, false
	}
	startCol := floorDiv(start.X-grid.OriginX, grid.SpacingX)
	startRow := floorDiv(start.Y-grid.OriginY, grid.SpacingY)
	maxCol, maxRow := 64, 64
	if grid.Width > 0 {
		maxCol = floorDiv(grid.Width-grid.OriginX, grid.SpacingX)
	}
	if grid.Height > 0 {
		maxRow = floorDiv(grid.Height-grid.OriginY, grid.SpacingY)
	}
	// 第 0 圈是它自己现在的位置（正挡着路），从第 1 圈找起。
	for radius := 1; radius <= max(maxCol, maxRow)+2; radius++ {
		for row := startRow - radius; row <= startRow+radius; row++ {
			for col := startCol - radius; col <= startCol+radius; col++ {
				if absInt(col-startCol) != radius && absInt(row-startRow) != radius {
					continue
				}
				if x, y := grid.OriginX+col*grid.SpacingX, grid.OriginY+row*grid.SpacingY; free(x, y) {
					return x, y, true
				}
			}
		}
	}
	return 0, 0, false
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// fenceRectsOverlap 报告左上角在 (ax,ay)、大小 aw×ah 的矩形和另一个矩形有没有重叠（只挨着边不算）。
func fenceRectsOverlap(ax, ay, aw, ah, bx, by, bw, bh int) bool {
	return ax < bx+bw && bx < ax+aw && ay < by+bh && by < ay+ah
}

// fenceScratchCell 在桌面上找一个临时格子：此刻没有图标占着、也不是任何图标的目标，离右下角越近越先选。
// index 是要挪过去的那个图标，它现在的位置不算「被占」。
func fenceScratchCell(index int, where, target map[int]FenceMove, grid FenceGrid) (int, int, bool) {
	columns, rows := 64, 64
	if grid.Width > 0 {
		columns = floorDiv(grid.Width-grid.OriginX, grid.SpacingX) + 1
	}
	if grid.Height > 0 {
		rows = floorDiv(grid.Height-grid.OriginY, grid.SpacingY) + 1
	}
	for row := rows - 1; row >= 0; row-- {
		for col := columns - 1; col >= 0; col-- {
			x, y := grid.OriginX+col*grid.SpacingX, grid.OriginY+row*grid.SpacingY
			if x < 0 || y < 0 || (grid.Width > 0 && x+grid.SpacingX > grid.Width) || (grid.Height > 0 && y+grid.SpacingY > grid.Height) {
				continue
			}
			taken := false
			for id, at := range where {
				if id != index && fenceRectsOverlap(x, y, grid.SpacingX, grid.SpacingY, at.X, at.Y, grid.SpacingX, grid.SpacingY) {
					taken = true
					break
				}
			}
			if taken {
				continue
			}
			for _, at := range target {
				if fenceRectsOverlap(x, y, grid.SpacingX, grid.SpacingY, at.X, at.Y, grid.SpacingX, grid.SpacingY) {
					taken = true
					break
				}
			}
			if !taken {
				return x, y, true
			}
		}
	}
	return 0, 0, false
}
