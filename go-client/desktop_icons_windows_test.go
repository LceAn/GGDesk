//go:build windows

package main

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// LVITEMW 必须和系统的一模一样大：它要原样写进资源管理器的进程里。
func TestLVItemWMatchesTheSystemLayout(t *testing.T) {
	if size := unsafe.Sizeof(lvItemW{}); size != 88 {
		t.Fatalf("LVITEMW 的大小是 %d，系统的是 88", size)
	}
	for field, want := range map[string]uintptr{
		"PszText": 24, "LParam": 40, "IGroup": 80,
	} {
		var got uintptr
		switch field {
		case "PszText":
			got = unsafe.Offsetof(lvItemW{}.PszText)
		case "LParam":
			got = unsafe.Offsetof(lvItemW{}.LParam)
		case "IGroup":
			got = unsafe.Offsetof(lvItemW{}.IGroup)
		}
		if got != want {
			t.Errorf("%s 的偏移是 %d，系统的是 %d", field, got, want)
		}
	}
	if remoteTextOffset != remoteItemOffset+int(unsafe.Sizeof(lvItemW{})) {
		t.Errorf("名称缓冲紧接在 LVITEMW 之后：现在是 %d", remoteTextOffset)
	}
}

// 只读实测：读这台机器真实桌面上的图标（序号、名称、位置），不挪动任何东西。
//
//	GGDESK_DESKTOP_LIVE=1 go test -count=1 -run TestDesktopIconsLiveReadOnly -v .
func TestDesktopIconsLiveReadOnly(t *testing.T) {
	if os.Getenv("GGDESK_DESKTOP_LIVE") != "1" {
		t.Skip("设 GGDESK_DESKTOP_LIVE=1 才读真实的桌面")
	}
	view, err := openDesktopView()
	if err != nil {
		t.Fatal(err)
	}
	defer view.Close()
	spacingX, spacingY := view.Spacing()
	width, height := view.ClientSize()
	t.Logf("列表窗口 0x%X：图标 %d 个，格子 %d×%d，视图 %d×%d，自动排列=%v 对齐网格=%v", view.list, view.Count(), spacingX, spacingY, width, height, view.AutoArrange(), view.SnapToGrid())
	icons, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	if len(icons) != view.Count() {
		t.Errorf("读到 %d 个，条数是 %d", len(icons), view.Count())
	}
	unnamed, outside := 0, 0
	for _, icon := range icons {
		if strings.TrimSpace(icon.Name) == "" {
			unnamed += 1
		}
		if icon.X < 0 || icon.Y < 0 || icon.X > width || icon.Y > height {
			outside += 1
		}
	}
	t.Logf("没有名称的 %d 个，落在视图范围外的 %d 个", unnamed, outside)
	sorted := append([]DesktopIcon(nil), icons...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Y/spacingY != sorted[j].Y/spacingY {
			return sorted[i].Y < sorted[j].Y
		}
		return sorted[i].X < sorted[j].X
	})
	for i, icon := range sorted {
		if i >= 14 {
			break
		}
		t.Logf("  #%-3d %-28s (%d,%d)", icon.Index, icon.Name, icon.X, icon.Y)
	}
	// 网格原点：已有图标的位置对格子取余，看系统把格子摆在哪儿。
	if spacingX > 0 && spacingY > 0 {
		columns, rows := map[int]int{}, map[int]int{}
		for _, icon := range icons {
			columns[icon.X/spacingX*spacingX] += 1
			rows[icon.Y/spacingY*spacingY] += 1
		}
		t.Logf("图标所在的列起点（像素: 个数）: %v", columns)
		t.Logf("图标所在的行起点（像素: 个数）: %v", rows)
		t.Logf("余数分布 x mod %d: %v | y mod %d: %v", spacingX, remainders(icons, spacingX, true), spacingY, remainders(icons, spacingY, false))
	}
}

// 真挪一次：把一个图标挪到附近的空格子，读回来核对，再挪回原位、再核对。只动这一个图标，怎么都要挪回去。
// 目标必须是空格子：桌面在图标落到别的图标占着的格子上时，会把后面的图标整体往后推（真机上踩过）。
//
//	GGDESK_DESKTOP_NUDGE=1 go test -count=1 -run TestDesktopIconsLiveNudge -v .
func TestDesktopIconsLiveNudge(t *testing.T) {
	if os.Getenv("GGDESK_DESKTOP_NUDGE") != "1" {
		t.Skip("设 GGDESK_DESKTOP_NUDGE=1 才挪真实的桌面图标（挪开再挪回）")
	}
	if idle := userIdleTime(); idle < 2*time.Minute {
		t.Skipf("有人在用电脑（空闲 %s），不动桌面", idle)
	}
	view, err := openDesktopView()
	if err != nil {
		t.Fatal(err)
	}
	defer view.Close()
	if view.AutoArrange() {
		t.Skip("桌面开着自动排列，位置由系统决定")
	}
	before, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	spacingX, spacingY := view.Spacing()
	width, _ := view.ClientSize()
	home := DesktopIcon{}
	for _, icon := range before {
		if strings.TrimSpace(icon.Name) != "" && icon.X >= 0 && icon.Y >= 0 && icon.X < width {
			home = icon
			break
		}
	}
	if home.Name == "" || spacingX <= 0 || spacingY <= 0 {
		t.Fatal("找不到可以挪的图标")
	}
	occupied := map[[2]int]bool{}
	for _, icon := range before {
		occupied[[2]int{icon.X, icon.Y}] = true
	}
	_, height := view.ClientSize()
	target, best := home, -1
	for row := 0; ; row++ {
		if home.Y+row*spacingY >= height {
			break
		}
		for _, step := range []int{1, -1} {
			candidate := DesktopIcon{X: home.X + step*spacingX, Y: home.Y + row*spacingY}
			if candidate.X < 0 || candidate.X+spacingX > width || occupied[[2]int{candidate.X, candidate.Y}] {
				continue
			}
			if distance := absDiff(candidate.X, home.X) + absDiff(candidate.Y, home.Y); best < 0 || distance < best {
				target, best = candidate, distance
			}
		}
	}
	if best < 0 {
		t.Skip("附近找不到空格子")
	}
	positionOf := func(icons []DesktopIcon) (int, int) {
		for _, icon := range icons {
			if icon.Index == home.Index {
				return icon.X, icon.Y
			}
		}
		return -1, -1
	}
	t.Logf("挪「%s」：原位 (%d,%d) → (%d,%d) → 原位", home.Name, home.X, home.Y, target.X, target.Y)
	if err := view.Move(home.Index, target.X, target.Y); err != nil {
		t.Fatal(err)
	}
	restored := false
	defer func() {
		if !restored {
			if err := view.Move(home.Index, home.X, home.Y); err != nil {
				t.Errorf("把「%s」挪回原位失败：%v（原位 (%d,%d)）", home.Name, err, home.X, home.Y)
			}
		}
	}()
	moved, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	if x, y := positionOf(moved); x != target.X || y != target.Y {
		t.Fatalf("挪过去之后读到 (%d,%d)，应为 (%d,%d)", x, y, target.X, target.Y)
	}
	if err := view.Move(home.Index, home.X, home.Y); err != nil {
		t.Fatal(err)
	}
	after, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	for _, icon := range after {
		if icon.X != before[icon.Index].X || icon.Y != before[icon.Index].Y {
			t.Errorf("图标 %q 现在在 (%d,%d)，原来是 (%d,%d)", icon.Name, icon.X, icon.Y, before[icon.Index].X, before[icon.Index].Y)
		}
	}
	restored = true
	if x, y := positionOf(after); x != home.X || y != home.Y {
		t.Errorf("挪回之后读到 (%d,%d)，应为 (%d,%d)", x, y, home.X, home.Y)
	}
}

// layoutStep 是挪动计划里的一步：把现在在 (fromX,fromY) 的那个图标（名字对得上才动）挪到 (toX,toY)。
type layoutStep struct {
	Name  string `json:"name"`
	FromX int    `json:"fx"`
	FromY int    `json:"fy"`
	ToX   int    `json:"tx"`
	ToY   int    `json:"ty"`
}

// applyLiveLayout 把真实桌面的图标挪到 want 给的位置上（按序号对上号），走不挤人的顺序（见 planFenceMoves），挪完全量核对。
func applyLiveLayout(t *testing.T, view *desktopView, want []DesktopIcon) {
	t.Helper()
	now, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	byIndex := map[int]DesktopIcon{}
	for _, icon := range want {
		byIndex[icon.Index] = icon
	}
	moves := []FenceMove{}
	for _, icon := range now {
		target, ok := byIndex[icon.Index]
		if !ok || (target.Name != "" && target.Name != icon.Name) {
			t.Fatalf("第 %d 个图标是「%s」，和要对的位置对不上，一个都不挪", icon.Index+1, icon.Name)
		}
		if target.X != icon.X || target.Y != icon.Y {
			moves = append(moves, FenceMove{Index: icon.Index, X: target.X, Y: target.Y})
		}
	}
	plan := planFenceMoves(now, moves, fenceGridFor(now, view))
	if plan.Forced != 0 {
		t.Fatalf("桌面上找不出空位让路，要硬挪 %d 次；为了不挤动别的图标，一个都不挪", plan.Forced)
	}
	for i, move := range plan.Moves {
		if err := view.Move(move.Index, move.X, move.Y); err != nil {
			t.Fatalf("第 %d 步（共 %d 步）失败：%v", i+1, len(plan.Moves), err)
		}
	}
	if wrong := assertLiveLayout(t, view, want); wrong != 0 {
		t.Errorf("挪完有 %d 个图标不在要对的位置上", wrong)
	}
}

// 按文件里的计划把桌面图标挪到位（用来把挪乱的桌面恢复原样）。文件是一个数组，每项
// {"name":"…","fx":…,"fy":…,"tx":…,"ty":…}：现在在 (fx,fy) 的那个图标（名字对得上才动）应该回到 (tx,ty)。
// 挪之前先核对桌面和计划对得上（每一步的出发点上都有图标、名字对得上、没有两个步骤指向同一个目标）。
//
//	GGDESK_LAYOUT_FILE=restore-order.json go test -count=1 -run TestDesktopIconsLiveApplyLayout -v .
func TestDesktopIconsLiveApplyLayout(t *testing.T) {
	path := os.Getenv("GGDESK_LAYOUT_FILE")
	if path == "" {
		t.Skip("设 GGDESK_LAYOUT_FILE=计划文件 才按计划挪真实的桌面图标")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var plan []layoutStep
	if err := json.Unmarshal(raw, &plan); err != nil || len(plan) == 0 {
		t.Fatalf("计划文件读不懂：%v", err)
	}
	if idle := userIdleTime(); idle < 15*time.Second {
		t.Skipf("有人在用电脑（空闲 %s），先不动桌面", idle)
	}
	view, err := openDesktopView()
	if err != nil {
		t.Fatal(err)
	}
	defer view.Close()
	if view.AutoArrange() {
		t.Skip("桌面开着自动排列，位置由系统决定")
	}
	now, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	at := map[[2]int]DesktopIcon{}
	for _, icon := range now {
		at[[2]int{icon.X, icon.Y}] = icon
	}
	want := append([]DesktopIcon(nil), now...)
	goals := map[[2]int]bool{}
	for i, step := range plan {
		from, to := [2]int{step.FromX, step.FromY}, [2]int{step.ToX, step.ToY}
		icon, ok := at[from]
		if !ok {
			t.Fatalf("第 %d 步：(%d,%d) 上现在没有图标，桌面和计划对不上，一个都没挪", i+1, step.FromX, step.FromY)
		}
		if step.Name != "" && icon.Name != step.Name {
			t.Fatalf("第 %d 步：(%d,%d) 上现在是「%s」，计划里是「%s」，桌面和计划对不上，一个都没挪", i+1, step.FromX, step.FromY, icon.Name, step.Name)
		}
		if goals[to] {
			t.Fatalf("第 %d 步：目标 (%d,%d) 前面已经有人要去了，一个都没挪", i+1, step.ToX, step.ToY)
		}
		goals[to] = true
		want[icon.Index] = DesktopIcon{Index: icon.Index, Name: icon.Name, X: step.ToX, Y: step.ToY}
	}
	t.Logf("按计划挪 %d 个图标", len(plan))
	applyLiveLayout(t, view, want)
}

func remainders(icons []DesktopIcon, spacing int, horizontal bool) map[int]int {
	result := map[int]int{}
	for _, icon := range icons {
		value := icon.Y
		if horizontal {
			value = icon.X
		}
		result[((value%spacing)+spacing)%spacing] += 1
	}
	return result
}
