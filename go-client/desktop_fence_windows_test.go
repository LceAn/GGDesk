//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeDesktopView 是测试用的桌面：图标在内存里，挪动只记下来。
type fakeDesktopView struct {
	icons       []DesktopIcon
	spacingX    int
	spacingY    int
	autoArrange bool
	moves       []FenceMove
	failOn      map[int]error // 挪到这些序号时报错
	opens       int
	crowded     int // 有几次挪动落到了别的图标占着的位置上（真桌面上这会挤动后面的图标）
}

func (v *fakeDesktopView) Close() {}

func (v *fakeDesktopView) Spacing() (int, int) { return v.spacingX, v.spacingY }

func (v *fakeDesktopView) AutoArrange() bool { return v.autoArrange }

func (v *fakeDesktopView) ClientSize() (int, int) { return 1920, 1080 }

func (v *fakeDesktopView) Icons() ([]DesktopIcon, error) {
	v.opens += 1
	return append([]DesktopIcon(nil), v.icons...), nil
}

func (v *fakeDesktopView) Move(index, x, y int) error {
	v.moves = append(v.moves, FenceMove{Index: index, X: x, Y: y})
	for i, other := range v.icons {
		if i != index && fenceRectsOverlap(x, y, v.spacingX, v.spacingY, other.X, other.Y, v.spacingX, v.spacingY) {
			v.crowded += 1
		}
	}
	if err, listed := v.failOn[index]; listed {
		return err
	}
	v.icons[index].X, v.icons[index].Y = x, y
	return nil
}

// newFenceTestService 造一个不碰真实桌面、真实配置、真实图层的桌面格子服务。stopLayer 被叫过时会在 shown 里记一个空请求。
func newFenceTestService(t *testing.T, view *fakeDesktopView) (*desktopFenceService, *[]fenceLayerRequest, *map[string]string) {
	t.Helper()
	settings := map[string]string{}
	shown := []fenceLayerRequest{}
	service := &desktopFenceService{
		panels:   DesktopPanelSettings{registry: testDesktopRegistry(t)},
		columns:  5,
		openView: func() (desktopIconView, error) { return view, nil },
		showLayer: func(request fenceLayerRequest) error {
			shownMu.Lock()
			shown = append(shown, request)
			shownMu.Unlock()
			return nil
		},
		startLayer: func() {},
		stopLayer: func() {
			shownMu.Lock()
			shown = append(shown, fenceLayerRequest{})
			shownMu.Unlock()
		},
		loadSetting: func(key string) string { return settings[key] },
		saveSetting: func(key, value string) { settings[key] = value },
		backupFile:  filepath.Join(t.TempDir(), desktopLayoutBackup),
		isDark:      func() bool { return false },
		now:         func() time.Time { return time.Date(2026, 12, 21, 20, 30, 0, 0, time.Local) },
	}
	t.Cleanup(service.stopPolling)
	return service, &shown, &settings
}

func sampleDesktop(t *testing.T) (*fakeDesktopView, []DesktopIcon) {
	t.Helper()
	desktop := t.TempDir()
	for _, name := range []string{"微信.lnk", "浏览器.lnk", "编辑器.lnk"} {
		if err := os.WriteFile(filepath.Join(desktop, name), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(desktop, "工作"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(desktop, "年度报告.pdf"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	// desktopDirs() 读的是真实的桌面目录，分类那一步在这里直接给结果，不去碰用户的桌面。
	original := desktopKindsOverride
	desktopKindsOverride = func() []string { return []string{desktop} }
	t.Cleanup(func() { desktopKindsOverride = original })
	icons := []DesktopIcon{
		{Index: 0, Name: "此电脑", X: 1748, Y: 2},
		{Index: 1, Name: "回收站", X: 1824, Y: 2},
		{Index: 2, Name: "微信", X: 22, Y: 86},
		{Index: 3, Name: "浏览器", X: 98, Y: 2},
		{Index: 4, Name: "工作", X: 174, Y: 170},
		{Index: 5, Name: "年度报告", X: 254, Y: 2},
		{Index: 6, Name: "编辑器", X: 22, Y: 2},
	}
	// 原来的位置交一份拷贝出去：假桌面挪图标时改的是它自己那一份。
	return &fakeDesktopView{icons: icons, spacingX: 76, spacingY: 84, failOn: map[int]error{}}, append([]DesktopIcon(nil), icons...)
}

// 整理：先记下原来的位置，再挪图标、记下格子、把格子画上；恢复：图标回到原位、格子撤掉。
func TestFenceServiceOrganizeAndRestore(t *testing.T) {
	view, original := sampleDesktop(t)
	service, shown, settings := newFenceTestService(t, view)

	state := service.state()
	if state.IconCount != 7 || state.Kinds["shortcut"] != 3 || state.Kinds["folder"] != 1 || state.Kinds["file"] != 1 || state.Kinds["system"] != 2 {
		t.Errorf("现状里的图标数 / 分类不对：%+v", state)
	}
	if !state.Supported || state.Enabled || state.HasBackup || state.HasLayout {
		t.Errorf("还没开过的现状不对：%+v", state)
	}

	report, err := service.organize()
	if err != nil {
		t.Fatal(err)
	}
	if report.Moved != 7 || report.Boxes != 4 || report.Counts["shortcut"] != 3 {
		t.Errorf("整理的结果不对：%+v", report)
	}
	// 整理本身就是把格子摆上去，所以整理等于把桌面格子打开。
	if !service.state().Enabled || (*settings)[settingFenceEnabled] != "true" {
		t.Errorf("整理之后桌面格子应当是开着的")
	}
	if len(view.moves) != 7 {
		t.Fatalf("挪了 %d 次，应为 7", len(view.moves))
	}
	if view.crowded != 0 {
		t.Errorf("有 %d 次挪动落到了别的图标占着的位置上，真桌面上这会把后面的图标挤走", view.crowded)
	}
	for _, move := range view.moves {
		if (move.X-22)%76 != 0 || (move.Y-2)%84 != 0 {
			t.Errorf("图标 #%d 被挪到 (%d,%d)，不在网格上", move.Index, move.X, move.Y)
		}
	}
	if len(*shown) != 1 || len((*shown)[0].boxes) != 4 {
		t.Fatalf("整理后应当画一次、四个格子，实际画了 %d 次", len(*shown))
	}
	for _, box := range (*shown)[0].boxes {
		if box.Title != fenceKindTitle(box.Kind) || box.Count == 0 {
			t.Errorf("画出来的格子不对：%+v", box)
		}
	}
	if (*settings)[settingFenceBoxes] == "" || len(parseFenceBoxSpecs((*settings)[settingFenceBoxes])) != 4 {
		t.Errorf("格子的位置没有记进配置：%q", (*settings)[settingFenceBoxes])
	}
	if _, err := os.Stat(service.backupFile); err != nil {
		t.Fatalf("整理前的位置没有备份：%v", err)
	}
	backup, err := readDesktopLayoutBackup(service.backupFile)
	if err != nil || backup.savedAt != "2026-12-21 20:30:00" || len(backup.icons) != 7 {
		t.Errorf("备份的内容不对：%v %+v", err, backup)
	}
	if after := service.state(); !after.HasLayout || !after.HasBackup || after.BackupAt != "2026-12-21 20:30:00" || len(after.Boxes) != 4 {
		t.Errorf("整理后的现状不对：%+v", after)
	}
	// 同样的事再刷新一遍：什么都没变，就不该再画一次。
	shownBefore := len(*shown)
	if err := service.refresh(); err != nil {
		t.Fatal(err)
	}
	if len(*shown) != shownBefore {
		t.Errorf("什么都没变也重画了一次")
	}

	restored, err := service.restore()
	if err != nil || restored != 7 {
		t.Fatalf("恢复：%d 个，err=%v", restored, err)
	}
	if view.crowded != 0 {
		t.Errorf("恢复时有 %d 次挪动落到了别的图标占着的位置上", view.crowded)
	}
	for i, icon := range view.icons {
		if icon.X != original[i].X || icon.Y != original[i].Y {
			t.Errorf("图标 %q 回到了 (%d,%d)，原来是 (%d,%d)", icon.Name, icon.X, icon.Y, original[i].X, original[i].Y)
		}
	}
	if (*settings)[settingFenceBoxes] != "" {
		t.Errorf("恢复之后格子的位置应当清掉")
	}
	if service.state().HasLayout {
		t.Errorf("恢复之后不该再有格子")
	}
	if last := (*shown)[len(*shown)-1]; len(last.boxes) != 0 {
		t.Errorf("恢复之后应当把图层收掉")
	}
}

// 开着「自动排列图标」时不整理：位置由系统管着，挪了也会被摆回去。
func TestFenceServiceRefusesWhenAutoArrangeIsOn(t *testing.T) {
	view, _ := sampleDesktop(t)
	view.autoArrange = true
	service, shown, _ := newFenceTestService(t, view)
	if _, err := service.organize(); !errors.Is(err, errDesktopAutoArrange) {
		t.Fatalf("应当拒绝整理，得到 %v", err)
	}
	if len(view.moves) != 0 || len(*shown) != 0 {
		t.Errorf("拒绝了就不该挪图标、不该画格子")
	}
	if _, err := os.Stat(service.backupFile); !os.IsNotExist(err) {
		t.Errorf("没有整理就不该留备份")
	}
}

// 挪到一半出错：到这一步为止挪了的算数，后面的不再挪；格子不摆出来；备份还在，错误里说清怎么办。
func TestFenceServiceReportsPartialMove(t *testing.T) {
	view, original := sampleDesktop(t)
	view.failOn[5] = errors.New("资源管理器没有回应")
	service, shown, _ := newFenceTestService(t, view)
	report, err := service.organize()
	if err == nil || !errors.Is(err, errFenceRestoreHint) {
		t.Fatalf("应当报错并提示可以恢复，得到 %v", err)
	}
	if !strings.Contains(err.Error(), "整理到一半出错") {
		t.Errorf("错误里没说清是整理到一半出错：%v", err)
	}
	away := 0
	for i, icon := range view.icons {
		if icon.X != original[i].X || icon.Y != original[i].Y {
			away += 1
		}
	}
	if away == 0 || away == len(view.icons) || report.Moved != away {
		t.Errorf("出错时挪走了 %d 个（报告 %d 个），应当是一部分：%+v", away, report.Moved, report)
	}
	if view.failOn[5] == nil || view.icons[5].X != original[5].X {
		t.Errorf("出错的那一步之后不该接着挪")
	}
	if _, readErr := readDesktopLayoutBackup(service.backupFile); readErr != nil {
		t.Errorf("出错之后备份也应当在：%v", readErr)
	}
	if service.state().Enabled || service.state().HasLayout || len(*shown) != 0 {
		t.Errorf("整理没完成就不该把格子摆出来：%+v", service.state())
	}
	// 同名图标一一对应，不会两个都回到同一个位置。
	view.failOn = map[int]error{}
	view.icons = append(view.icons, DesktopIcon{Index: 7, Name: "编辑器", X: 900, Y: 600})
	if restored, err := service.restore(); err != nil || restored != away {
		t.Errorf("恢复：%d 个（应=%d），err=%v", restored, away, err)
	}
	if view.crowded != 0 {
		t.Errorf("有 %d 次挪动落到了别的图标占着的位置上", view.crowded)
	}
	for i, icon := range view.icons[:len(original)] {
		if icon.X != original[i].X || icon.Y != original[i].Y {
			t.Errorf("图标 %q 回到了 (%d,%d)，原来是 (%d,%d)", icon.Name, icon.X, icon.Y, original[i].X, original[i].Y)
		}
	}
}

// 开关：开了但没有排过版时什么都不画；关了把图层收掉。
func TestFenceServiceToggle(t *testing.T) {
	view, _ := sampleDesktop(t)
	service, shown, settings := newFenceTestService(t, view)
	if err := service.setEnabled(true); err != nil {
		t.Fatal(err)
	}
	if (*settings)[settingFenceEnabled] != "true" || !service.state().Enabled {
		t.Errorf("开关没有存下来")
	}
	if len(*shown) != 0 {
		t.Errorf("没有排过版就不该画格子")
	}
	if err := service.setColumns(99); err != nil {
		t.Fatal(err)
	}
	if service.state().Columns != fenceMaxColumn || (*settings)[settingFenceColumns] != strconv.Itoa(fenceMaxColumn) {
		t.Errorf("列数应当收到上限并存下来")
	}
	if _, err := service.organize(); err != nil {
		t.Fatal(err)
	}
	if err := service.setEnabled(false); err != nil {
		t.Fatal(err)
	}
	last := (*shown)[len(*shown)-1]
	if len(last.boxes) != 0 {
		t.Errorf("关掉之后应当把图层藏起来")
	}
	// 关掉格子不影响备份：图标还在格子里，恢复就是把它们放回原位。
	if restored, err := service.restore(); err != nil || restored != 7 {
		t.Errorf("恢复：%d 个，err=%v", restored, err)
	}
	if view.crowded != 0 {
		t.Errorf("有 %d 次挪动落到了别的图标占着的位置上", view.crowded)
	}
}

func TestFenceServiceHidingBoxesKeepsWidgetPolling(t *testing.T) {
	view, _ := sampleDesktop(t)
	service, shown, _ := newFenceTestService(t, view)
	service.enabled = true
	service.widgets.Clock = true
	service.startPolling()
	stop := service.stopPoll
	defer service.shutdown()
	if err := service.setEnabled(false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stop:
		t.Fatal("隐藏格子时停止了组件位置刷新")
	default:
	}
	if len(*shown) != 1 || len((*shown)[0].widgets) != 1 || len((*shown)[0].boxes) != 0 {
		t.Fatalf("隐藏格子后应保留时钟：%+v", *shown)
	}
	if err := service.setWidgets(DesktopWidgetSettings{}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stop:
	default:
		t.Fatal("关闭全部组件和格子后仍在轮询")
	}
}

// assertLiveLayout 核对真实桌面上的图标是不是都在 want 给的位置上（按序号对上号，名字对不上也算错），返回不对的个数。
func assertLiveLayout(t *testing.T, view *desktopView, want []DesktopIcon) int {
	t.Helper()
	now, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	byIndex := map[int]DesktopIcon{}
	for _, icon := range want {
		byIndex[icon.Index] = icon
	}
	wrong := 0
	for _, icon := range now {
		target, ok := byIndex[icon.Index]
		if !ok || icon.Name != target.Name || icon.X != target.X || icon.Y != target.Y {
			wrong += 1
			if wrong <= 12 {
				where := "（备份里没有它）"
				if ok {
					where = fmt.Sprintf("，应为 (%d,%d)", target.X, target.Y)
				}
				t.Logf("图标 #%d「%s」在 (%d,%d)%s", icon.Index, icon.Name, icon.X, icon.Y, where)
			}
		}
	}
	return wrong + absDiff(len(now), len(want))
}

// 真桌面上整理再恢复一个来回：走正式的整理 / 恢复代码，真的挪图标，只是不画格子。
// 挪之前把全部图标的位置另存一份；不管中间出什么事，最后都恢复原位并全量核对，核对不过就照另存的那份放回去。
//
//	GGDESK_FENCE_LIVE=1 go test -count=1 -run TestFenceServiceLiveOrganizeRoundTrip -v .
func TestFenceServiceLiveOrganizeRoundTrip(t *testing.T) {
	if os.Getenv("GGDESK_FENCE_LIVE") != "1" {
		t.Skip("设 GGDESK_FENCE_LIVE=1 才在真实的桌面上整理再恢复一个来回")
	}
	if idle := userIdleTime(); idle < 2*time.Minute {
		t.Skipf("有人在用电脑（空闲 %s），不动桌面", idle)
	}
	safetyDir := os.Getenv("GGDESK_FENCE_LIVE_DIR")
	if safetyDir == "" {
		safetyDir = t.TempDir()
	}
	if err := os.MkdirAll(safetyDir, 0755); err != nil {
		t.Fatal(err)
	}
	view, err := openDesktopView()
	if err != nil {
		t.Fatal(err)
	}
	before, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	safety, _ := json.MarshalIndent(before, "", " ")
	if err := os.WriteFile(filepath.Join(safetyDir, "desktop-layout-live-safety.json"), safety, 0644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d 个图标，原位另存在 %s", len(before), safetyDir)
	view.Close()

	service := &desktopFenceService{
		columns:     5,
		openView:    func() (desktopIconView, error) { return openDesktopView() },
		showLayer:   func(fenceLayerRequest) error { return nil },
		startLayer:  func() {},
		stopLayer:   func() {},
		loadSetting: func(string) string { return "" },
		saveSetting: func(string, string) {},
		backupFile:  filepath.Join(safetyDir, desktopLayoutBackup),
		isDark:      func() bool { return false },
		now:         time.Now,
	}
	// 不管测试怎么结束，桌面都要回到原样。
	restored := false
	defer func() {
		if restored {
			return
		}
		view, err := openDesktopView()
		if err != nil {
			t.Error(err)
			return
		}
		defer view.Close()
		if n, err := service.restore(); err != nil {
			t.Errorf("用恢复功能放回去：%d 个，%v", n, err)
		}
		if wrong := assertLiveLayout(t, view, before); wrong != 0 {
			t.Errorf("恢复之后还有 %d 个图标不在原位，照另存的那份放回去", wrong)
			applyLiveLayout(t, view, before)
			if wrong := assertLiveLayout(t, view, before); wrong != 0 {
				t.Errorf("照另存的那份放回去之后仍有 %d 个图标不在原位", wrong)
			}
		}
	}()

	started := time.Now()
	report, err := service.organize()
	if err != nil {
		t.Fatalf("整理：%+v, %v", report, err)
	}
	t.Logf("整理用时 %s", time.Since(started).Round(time.Millisecond))
	// 已经在目标格子上的不用挪，所以挪动的个数可以比图标总数少。
	if report.Moved <= 0 || report.Moved > len(before) {
		t.Errorf("整理挪了 %d 个图标，桌面上有 %d 个", report.Moved, len(before))
	}
	view, err = openDesktopView()
	if err != nil {
		t.Fatal(err)
	}
	after, err := view.Icons()
	if err != nil {
		t.Fatal(err)
	}
	grid := fenceGridFor(after, view)
	classifyDesktopIcons(after, desktopIconKinds(desktopDirs()))
	service.mu.Lock()
	specs := service.specs
	service.mu.Unlock()
	offGrid, misplaced := 0, 0
	for _, icon := range after {
		if (icon.X-grid.OriginX)%grid.SpacingX != 0 || (icon.Y-grid.OriginY)%grid.SpacingY != 0 || icon.X < 0 || icon.Y < 0 || icon.X+grid.SpacingX > grid.Width || icon.Y+grid.SpacingY > grid.Height {
			offGrid += 1
		}
		for _, spec := range specs {
			if inside := spec.Contains(icon, grid); inside != (icon.Kind == spec.Kind) {
				misplaced += 1
			}
		}
	}
	counts := countFenceIcons(specs, after, grid)
	for i, spec := range specs {
		t.Logf("格子「%s」：%d 个图标", fenceKindTitle(spec.Kind), counts[i])
	}
	view.Close()
	if offGrid != 0 || misplaced != 0 {
		t.Errorf("整理之后：不在网格上 %d 个，放错了格子的判定 %d 处", offGrid, misplaced)
	}

	started = time.Now()
	n, err := service.restore()
	if err != nil {
		t.Fatalf("恢复：%d 个，%v", n, err)
	}
	t.Logf("恢复 %d 个，用时 %s", n, time.Since(started).Round(time.Millisecond))
	view, err = openDesktopView()
	if err != nil {
		t.Fatal(err)
	}
	wrong := assertLiveLayout(t, view, before)
	view.Close()
	if wrong != 0 {
		t.Errorf("恢复之后有 %d 个图标不在原位", wrong)
	}
	restored = wrong == 0
}

// 整理过之后再整理是「归位新图标」：不覆盖最初那份备份（恢复才能一路退回去），新图标归进格子；
// 现状里带着桌面的量法和每个图标的位置（界面照着画缩略的桌面），掉在格子外的图标数得出来。
func TestFenceServiceReorganizeKeepsOriginalBackupAndTidiesNewcomers(t *testing.T) {
	view, original := sampleDesktop(t)
	service, _, _ := newFenceTestService(t, view)
	// 还没整理过：现状里带着「整理之后会是什么样」——四个格子、一个图标都没挪。
	before := service.state()
	if len(before.Plan) != 4 || before.Plan[0].Kind != "shortcut" || before.Plan[0].Count != 3 || len(view.moves) != 0 || len(before.Boxes) != 0 {
		t.Errorf("整理之前的预览不对：%+v（挪了 %d 次）", before.Plan, len(view.moves))
	}
	if _, err := service.organize(); err != nil {
		t.Fatal(err)
	}

	state := service.state()
	if state.Grid.SpacingX != 76 || state.Grid.SpacingY != 84 || state.Grid.OriginX != 22 || state.Grid.OriginY != 2 || state.Grid.Width != 1920 || state.Grid.Height <= 0 || state.Grid.Height > 1080 {
		t.Errorf("现状里的桌面量法不对：%+v", state.Grid)
	}
	if len(before.PlanIcons) != len(state.Icons) {
		t.Fatalf("missing preview icons: %+v", before.PlanIcons)
	}
	for i, icon := range state.Icons {
		if icon != before.PlanIcons[i] || before.Icons[i].X != original[i].X || before.Icons[i].Y != original[i].Y {
			t.Errorf("preview did not match actual layout for %s", icon.Name)
		}
	}
	if len(state.Icons) != 7 || state.Icons[0].Kind != "system" || state.Icons[0].Name != "此电脑" || state.Icons[0].X <= 0 {
		t.Errorf("现状里没有带上图标和位置：%+v", state.Icons)
	}
	if state.Stray != 0 {
		t.Errorf("刚整理完不该有图标掉在外面：%d", state.Stray)
	}
	if state.Plan == nil || len(state.Plan) != 0 {
		t.Errorf("已经整理过了就不该再给「整理之后」的预览：%+v", state.Plan)
	}

	// 整理之后用户又往桌面上存了个快捷方式，正好落在「浏览器」原来的位置上。
	view.icons = append(view.icons, DesktopIcon{Index: 7, Name: "编辑器", X: 98, Y: 2})
	if state := service.state(); state.Stray != 1 || len(state.Boxes) != 4 {
		t.Errorf("新图标掉在格子外，应当数出 1 个：%+v", state)
	}
	service.now = func() time.Time { return time.Date(2026, 12, 22, 9, 0, 0, 0, time.Local) }
	view.moves = nil
	report, err := service.organize()
	if err != nil {
		t.Fatal(err)
	}
	if report.Moved != 4 || view.crowded != 0 {
		t.Errorf("归位只该动快捷方式那一格里的 4 个，实际挪了 %d 个、挤到 %d 次", report.Moved, view.crowded)
	}
	if state := service.state(); state.Stray != 0 {
		t.Errorf("归位之后不该还有图标掉在外面：%d", state.Stray)
	}
	// 备份还是最初整理之前的那一份，没有被第二次整理改写。
	backup, err := readDesktopLayoutBackup(service.backupFile)
	if err != nil || backup.savedAt != "2026-12-21 20:30:00" || len(backup.icons) != 7 {
		t.Errorf("再整理一次之后备份变了：%v %+v", err, backup)
	}

	// 恢复：原来的 7 个回到最初的位置，新图标不挡道（挪到旁边的空位上）。
	restored, err := service.restore()
	if err != nil || restored != 7 {
		t.Fatalf("恢复：%d 个，err=%v", restored, err)
	}
	if view.crowded != 0 {
		t.Errorf("恢复时有 %d 次挪动落到了别的图标占着的位置上", view.crowded)
	}
	for i, icon := range view.icons[:7] {
		if icon.X != original[i].X || icon.Y != original[i].Y {
			t.Errorf("图标 %q 回到了 (%d,%d)，原来是 (%d,%d)", icon.Name, icon.X, icon.Y, original[i].X, original[i].Y)
		}
	}
	// 让开的位置是离它最近的空格子：上一行左边那一格（(22,2) 和 (98,2) 都是别人要回去的位置）。
	if newcomer := view.icons[7]; newcomer.X != 22 || newcomer.Y != 170 {
		t.Errorf("新图标应当让到旁边的空位 (22,170)，实际在 (%d,%d)", newcomer.X, newcomer.Y)
	}

	// 恢复之后再整理：桌面已经不在格子里了，这一次的位置重新记成「整理前」。
	view.moves = nil
	if _, err := service.organize(); err != nil {
		t.Fatal(err)
	}
	if backup, err := readDesktopLayoutBackup(service.backupFile); err != nil || backup.savedAt != "2026-12-22 09:00:00" || len(backup.icons) != 8 {
		t.Errorf("恢复之后再整理应当重新备份：%v %+v", err, backup)
	}
}

// 还没整理过时现状里带着「整理之后会是什么样」：跟着「每个格子最多几列」变，只是一个算出来的预览，图标一个都不挪。
func TestFenceServicePlanFollowsColumnSetting(t *testing.T) {
	view, _ := sampleDesktop(t)
	view.icons = nil
	for i := 0; i < 7; i++ {
		view.icons = append(view.icons, DesktopIcon{Index: i, Name: "微信", X: 22 + (i%5)*76, Y: 2 + (i/5)*84})
	}
	service, _, _ := newFenceTestService(t, view)
	boxWidth := func(cols int) int { return cols*76 + 2*fencePadX }
	boxHeight := func(rows int) int { return rows*84 + fenceHeaderPX + fencePadTop + fencePadBottom }
	if plan := service.state().Plan; len(plan) != 1 || plan[0].Kind != "shortcut" || plan[0].Count != 7 || plan[0].W != boxWidth(5) || plan[0].H != boxHeight(2) {
		t.Errorf("五列时的预览不对：%+v", plan)
	}
	if err := service.setColumns(3); err != nil {
		t.Fatal(err)
	}
	if plan := service.state().Plan; len(plan) != 1 || plan[0].W != boxWidth(3) || plan[0].H != boxHeight(3) {
		t.Errorf("三列时的预览不对：%+v", plan)
	}
	if len(view.moves) != 0 {
		t.Errorf("只是算预览，不该挪图标（挪了 %d 次）", len(view.moves))
	}
	view.autoArrange = true
	if plan := service.state().Plan; plan == nil || len(plan) != 0 {
		t.Errorf("开着「自动排列图标」时排不了，不该给预览：%+v", plan)
	}
}

// 进度：每走一步报一次，最后一步报「全部走完」；整理和恢复各报各的。
func TestFenceServiceReportsProgress(t *testing.T) {
	view, _ := sampleDesktop(t)
	service, _, _ := newFenceTestService(t, view)
	type step struct {
		stage string
		done  int
		total int
	}
	seen := []step{}
	service.progress = func(stage string, done, total int) { seen = append(seen, step{stage: stage, done: done, total: total}) }
	if _, err := service.organize(); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 8 || seen[0].done != 0 || seen[6].done != 6 || seen[7].done != 7 || seen[0].total != 7 || seen[7].total != 7 {
		t.Fatalf("整理的进度是 %+v", seen)
	}
	seen = seen[:0]
	if _, err := service.restore(); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 8 || seen[0].stage != "restore" || seen[7].stage != "restore" || seen[7].done != 7 || seen[7].total != 7 {
		t.Fatalf("恢复的进度是 %+v", seen)
	}
}
