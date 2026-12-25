package main

import (
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNormalizeFenceColumns(t *testing.T) {
	for input, want := range map[int]int{0: 2, 1: 2, 3: 3, 10: 10, 99: 10, -4: 2} {
		if got := normalizeFenceColumns(input); got != want {
			t.Errorf("normalizeFenceColumns(%d) = %d，应为 %d", input, got, want)
		}
	}
}

func TestFenceBoxColumns(t *testing.T) {
	cases := []struct {
		count, maxRows, columns, want int
	}{
		{1, 11, 5, 1},    // 一个图标一列
		{3, 11, 5, 3},    // 三个图标排一行
		{20, 11, 5, 5},   // 用满允许的宽度
		{100, 11, 5, 10}, // 允许 5 列也装不下高度：加宽到装得下为止
		{30, 1, 5, 30},   // 只有一行高：横着排出去
	}
	for _, c := range cases {
		if got := fenceBoxColumns(c.count, c.maxRows, c.columns); got != c.want {
			t.Errorf("fenceBoxColumns(%d, %d, %d) = %d，应为 %d", c.count, c.maxRows, c.columns, got, c.want)
		}
		rows := (c.count + c.want - 1) / c.want
		if rows > c.maxRows && c.want >= c.columns {
			t.Errorf("fenceBoxColumns(%d, %d, %d)：宽度已经放开，还是装不下高度", c.count, c.maxRows, c.columns)
		}
	}
}

func TestFenceGridOrigin(t *testing.T) {
	icons := []DesktopIcon{{X: 22, Y: 2}, {X: 98, Y: 86}, {X: 174, Y: 338}}
	if x, y := fenceGridOrigin(icons, 76, 84); x != 22 || y != 2 {
		t.Errorf("原点是 (%d,%d)，应为 (22,2)", x, y)
	}
	if x, y := fenceGridOrigin(nil, 76, 84); x != 0 || y != 0 {
		t.Errorf("没有图标时原点是 (%d,%d)，应为 (0,0)", x, y)
	}
}

func TestClassifyDesktopIcons(t *testing.T) {
	desktop := t.TempDir()
	public := t.TempDir()
	for name, kind := range map[string]string{"微信.lnk": "file", "工作": "dir", "年度报告.pdf": "file", "note.txt": "file", "网页.url": "file", ".hidden": "file"} {
		if kind == "dir" {
			if err := os.Mkdir(filepath.Join(desktop, name), 0755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(filepath.Join(desktop, name), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(public, "公共工具.lnk"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	kinds := desktopIconKinds([]string{desktop, public, filepath.Join(desktop, "不存在")})
	icons := []DesktopIcon{
		{Name: "微信"}, {Name: "工作"}, {Name: "年度报告"}, {Name: "note.txt"}, {Name: "网页"}, {Name: "公共工具"}, {Name: "此电脑"}, {Name: "回收站"},
	}
	classifyDesktopIcons(icons, kinds)
	want := []string{"shortcut", "folder", "file", "file", "shortcut", "shortcut", "system", "system"}
	got := []string{}
	for _, icon := range icons {
		got = append(got, icon.Kind)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("分类是 %v，应为 %v", got, want)
	}
}

// 排版：144 个图标、这台机器的网格（格子 76×84，原点 (22,2)，宽 1920，可用高度 1032）。
func TestLayoutDesktopFences(t *testing.T) {
	icons := makeIcons(map[string]int{"shortcut": 100, "folder": 20, "file": 14, "system": 10})
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 22, OriginY: 2, Width: 1920, Height: 1032}
	layout := layoutDesktopFences(icons, grid, 5)

	if len(layout.Moves) != 144 || len(layout.Specs) != 4 || len(layout.Boxes) != 4 {
		t.Fatalf("挪动 %d 次、格子 %d/%d 个，应为 144、4、4", len(layout.Moves), len(layout.Specs), len(layout.Boxes))
	}
	seen := map[int]bool{}
	cells := map[[2]int]bool{}
	for _, move := range layout.Moves {
		if seen[move.Index] {
			t.Errorf("图标 #%d 被挪了两次", move.Index)
		}
		seen[move.Index] = true
		if (move.X-grid.OriginX)%grid.SpacingX != 0 || (move.Y-grid.OriginY)%grid.SpacingY != 0 {
			t.Errorf("图标 #%d 的目标 (%d,%d) 不在网格上", move.Index, move.X, move.Y)
		}
		cell := [2]int{(move.X - grid.OriginX) / grid.SpacingX, (move.Y - grid.OriginY) / grid.SpacingY}
		if cells[cell] {
			t.Errorf("两个图标被放到同一格 (%d,%d)", cell[0], cell[1])
		}
		cells[cell] = true
	}
	for i := range icons {
		if !seen[i] {
			t.Errorf("图标 #%d 没有目标位置", i)
		}
	}
	for i, box := range layout.Boxes {
		if box.X < 0 || box.Y < 0 || box.X+box.W > grid.Width || box.Y+box.H > grid.Height {
			t.Errorf("格子 %d（%s）出了屏幕：(%d,%d) %d×%d", i, box.Title, box.X, box.Y, box.W, box.H)
		}
		if box.Count == 0 || box.Title != fenceKindTitle(box.Kind) {
			t.Errorf("格子 %d 的标题 %q、数量 %d 不对", i, box.Title, box.Count)
		}
		for j := 0; j < i; j++ {
			if other := layout.Boxes[j]; box.X < other.X+other.W && other.X < box.X+box.W && box.Y < other.Y+other.H && other.Y < box.Y+box.H {
				t.Errorf("格子 %d 和 %d 重叠", i, j)
			}
		}
	}
	// 挪完之后，每个格子框住的正好是它那一类图标。
	moved := append([]DesktopIcon(nil), icons...)
	for _, move := range layout.Moves {
		moved[move.Index].X, moved[move.Index].Y = move.X, move.Y
	}
	counts := countFenceIcons(layout.Specs, moved, grid)
	for i, spec := range layout.Specs {
		if counts[i] != layout.Boxes[i].Count {
			t.Errorf("格子 %d（%s）里实际有 %d 个图标，标题写的是 %d", i, spec.Kind, counts[i], layout.Boxes[i].Count)
		}
		for _, icon := range moved {
			if inside := spec.Contains(icon, grid); inside != (icon.Kind == spec.Kind) {
				t.Errorf("图标 %q（%s）在格子 %s 里面 = %v", icon.Name, icon.Kind, spec.Kind, inside)
			}
		}
	}
	// 第一行格子上面要放得下标题栏：格子的顶边不能出屏幕顶。
	if layout.Boxes[0].Y < 0 {
		t.Errorf("第一个格子的顶边是 %d，标题栏被切掉了", layout.Boxes[0].Y)
	}
}

// 同类图标按阅读顺序排进格子：先上后下、先左后右。
func TestLayoutKeepsReadingOrder(t *testing.T) {
	icons := []DesktopIcon{
		{Index: 0, Name: "C", Kind: "shortcut", X: 22 + 76, Y: 2 + 84},
		{Index: 1, Name: "A", Kind: "shortcut", X: 22, Y: 2},
		{Index: 2, Name: "B", Kind: "shortcut", X: 22, Y: 2 + 84},
	}
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, Width: 1920, Height: 1032}
	layout := layoutDesktopFences(icons, grid, 5)
	// 原点是 (0,0) 时第一行格子上面放不下标题栏，图标从第二行起。
	want := []FenceMove{{Index: 1, X: 0, Y: 84}, {Index: 2, X: 76, Y: 84}, {Index: 0, X: 2 * 76, Y: 84}}
	if !reflect.DeepEqual(layout.Moves, want) {
		t.Errorf("目标位置是 %v，应为 %v", layout.Moves, want)
	}
}

// 小屏幕、图标很多：宁可格子比「最多几列」宽，也不能让图标掉出屏幕。
func TestLayoutFitsSmallScreens(t *testing.T) {
	icons := makeIcons(map[string]int{"shortcut": 80})
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 22, OriginY: 2, Width: 1280, Height: 704}
	layout := layoutDesktopFences(icons, grid, 3)
	for _, move := range layout.Moves {
		if move.Y >= grid.Height {
			t.Fatalf("图标 #%d 的目标 y=%d 超出了可用高度 %d", move.Index, move.Y, grid.Height)
		}
	}
	if box := layout.Boxes[0]; box.X+box.W > grid.Width {
		t.Errorf("格子宽 %d，出了屏幕", box.W)
	}
}

func TestFenceSpecRoundTripAndGeometry(t *testing.T) {
	specs := []FenceBoxSpec{{Kind: "shortcut", Col: 0, Row: 1, Cols: 5, Rows: 4}, {Kind: "system", Col: 6, Row: 1, Cols: 2, Rows: 1}}
	if back := parseFenceBoxSpecs(encodeFenceBoxSpecs(specs)); !reflect.DeepEqual(back, specs) {
		t.Errorf("存回去再读出来变了：%v", back)
	}
	if got := parseFenceBoxSpecs("not json"); got != nil {
		t.Errorf("写坏的内容应当读成没有格子，得到 %v", got)
	}
	if got := parseFenceBoxSpecs(`[{"kind":"bogus","col":0,"row":0,"cols":1,"rows":1},{"kind":"file","col":-1,"row":0,"cols":1,"rows":1},{"kind":"file","col":0,"row":0,"cols":0,"rows":1}]`); len(got) != 0 {
		t.Errorf("不合法的格子应当被丢掉，得到 %v", got)
	}
	if encodeFenceBoxSpecs(nil) != "" {
		t.Errorf("没有格子时应当写成空串")
	}

	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 22, OriginY: 2, Width: 1920, Height: 1032}
	box := specs[0].Box(grid, 20)
	if box.X != 22-10 || box.W != 5*76+20 {
		t.Errorf("格子的左右边不对：x=%d w=%d", box.X, box.W)
	}
	if top := 2 + 84 - 26 - 2; box.Y != top {
		t.Errorf("格子的顶边是 %d，应为 %d（标题栏在第一行图标上面）", box.Y, top)
	}
	if box.H != 4*84+26+2+8 {
		t.Errorf("格子的高是 %d", box.H)
	}
	if box.Title != "快捷方式" || box.Count != 20 {
		t.Errorf("标题 %q、数量 %d", box.Title, box.Count)
	}
	inside := DesktopIcon{X: 22 + 4*76, Y: 2 + 4*84}
	if !specs[0].Contains(inside, grid) {
		t.Errorf("格子里的最后一个图标应当算在格子里")
	}
	below := DesktopIcon{X: 22, Y: 2 + 5*84}
	if specs[0].Contains(below, grid) {
		t.Errorf("格子下面的图标不该算在格子里")
	}
	// 原点左上方（负方向）的图标：按它占的那一格算，不能因为整除向零取整被算进第 0 列。
	if specs[0].Contains(DesktopIcon{X: 0, Y: 100}, grid) {
		t.Errorf("网格原点左边的图标不该算进格子")
	}
}

func TestFloorDiv(t *testing.T) {
	for _, c := range []struct{ a, b, want int }{{22, 76, 0}, {-10, 76, -1}, {100, 76, 1}, {7, 0, 0}, {-160, 76, -3}} {
		if got := floorDiv(c.a, c.b); got != c.want {
			t.Errorf("floorDiv(%d,%d) = %d，应为 %d", c.a, c.b, got, c.want)
		}
	}
}

// makeIcons 造一批已经分好类、位置各不相同的图标。
func makeIcons(counts map[string]int) []DesktopIcon {
	icons := []DesktopIcon{}
	for _, kind := range fenceKinds {
		for i := 0; i < counts[kind.Kind]; i++ {
			n := len(icons)
			icons = append(icons, DesktopIcon{Index: n, Name: kind.Kind + "-" + string(rune('A'+n%26)) + "-" + string(rune('a'+n/26)), Kind: kind.Kind, X: 22 + (n%12)*76, Y: 2 + (n/12)*84})
		}
	}
	return icons
}

// simulateFencePlan 模拟一个会挤人的桌面：按顺序执行计划，哪一步落到了别的图标正占着的位置上就记一笔。
// 返回执行完之后每个图标按序号的位置，和记下的挤人次数。
func simulateFencePlan(t *testing.T, icons []DesktopIcon, plan FencePlan, grid FenceGrid) (map[int]FenceMove, int) {
	t.Helper()
	at := map[int]FenceMove{}
	for _, icon := range icons {
		at[icon.Index] = FenceMove{Index: icon.Index, X: icon.X, Y: icon.Y}
	}
	crowded := 0
	for step, move := range plan.Moves {
		if _, ok := at[move.Index]; !ok {
			t.Fatalf("第 %d 步挪的是不存在的图标 #%d", step+1, move.Index)
		}
		for id, other := range at {
			if id != move.Index && fenceRectsOverlap(move.X, move.Y, grid.SpacingX, grid.SpacingY, other.X, other.Y, grid.SpacingX, grid.SpacingY) {
				crowded += 1
				if crowded <= 5 {
					t.Logf("第 %d 步：图标 #%d 落到 (%d,%d)，挤到了 #%d", step+1, move.Index, move.X, move.Y, id)
				}
			}
		}
		at[move.Index] = move
	}
	return at, crowded
}

// endsAtTargets 核对执行完之后每个图标都在给它的目标上；借道的那些也到了。
func endsAtGoals(t *testing.T, at map[int]FenceMove, moves []FenceMove) {
	t.Helper()
	for _, goal := range moves {
		if got := at[goal.Index]; got.X != goal.X || got.Y != goal.Y {
			t.Errorf("图标 #%d 最后在 (%d,%d)，目标是 (%d,%d)", goal.Index, got.X, got.Y, goal.X, goal.Y)
		}
	}
}

func TestFenceRectsOverlap(t *testing.T) {
	if !fenceRectsOverlap(22, 2, 76, 84, 90, 60, 76, 84) || !fenceRectsOverlap(0, 0, 10, 10, 0, 0, 1, 1) {
		t.Errorf("压在一起的矩形应当算重叠")
	}
	// 只挨着边、只碰一个角都不算。
	if fenceRectsOverlap(22, 2, 76, 84, 98, 2, 76, 84) || fenceRectsOverlap(22, 2, 76, 84, 98, 86, 76, 84) || fenceRectsOverlap(22, 2, 76, 84, -54, 2, 76, 84) {
		t.Errorf("挨着的矩形不该算重叠")
	}
}

// 两个图标互换位置、三个图标转圈：每一个都被别人挡着，得先借道临时格子。
func TestPlanFenceMovesOpensCycles(t *testing.T) {
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 22, OriginY: 2, Width: 1280, Height: 704}

	icons := []DesktopIcon{{Index: 0, X: 22, Y: 2}, {Index: 1, X: 98, Y: 2}}
	plan := planFenceMoves(icons, []FenceMove{{Index: 0, X: 98, Y: 2}, {Index: 1, X: 22, Y: 2}}, grid)
	if plan.Detours != 1 || plan.Forced != 0 || len(plan.Moves) != 3 {
		t.Errorf("互换：借道 %d 次、硬挪 %d 次、共 %d 步，应为 1、0、3", plan.Detours, plan.Forced, len(plan.Moves))
	}
	at, crowded := simulateFencePlan(t, icons, plan, grid)
	endsAtGoals(t, at, []FenceMove{{Index: 0, X: 98, Y: 2}, {Index: 1, X: 22, Y: 2}})
	if crowded != 0 {
		t.Errorf("互换挤到了 %d 次别的图标", crowded)
	}

	icons = make([]DesktopIcon, 3)
	for i := range icons {
		icons[i] = DesktopIcon{Index: i, X: 22 + i*76, Y: 2}
	}
	rotate := []FenceMove{{Index: 0, X: 174, Y: 2}, {Index: 1, X: 22, Y: 2}, {Index: 2, X: 98, Y: 2}}
	plan = planFenceMoves(icons, rotate, grid)
	if plan.Detours != 1 || plan.Forced != 0 {
		t.Errorf("转圈：借道 %d 次、硬挪 %d 次，应为 1、0", plan.Detours, plan.Forced)
	}
	// 临时格子不能压在任何图标或目标上，也得在屏幕里。
	var detour FenceMove
	for _, move := range plan.Moves {
		if move.Y != 2 {
			detour = move
		}
	}
	if detour.Index > 2 || detour.X < 22 || detour.X+76 > 1280 || detour.Y+84 > 704 {
		t.Errorf("临时格子选在了 (%d,%d)", detour.X, detour.Y)
	}
	at, crowded = simulateFencePlan(t, icons, plan, grid)
	endsAtGoals(t, at, rotate)
	if crowded != 0 {
		t.Errorf("转圈挤到了 %d 次别的图标", crowded)
	}
}

// 桌面满到连一个临时格子都没有：只能硬挪一步把圈打开，但最后也都到位。
func TestPlanFenceMovesForcesWhenDesktopIsFull(t *testing.T) {
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 0, OriginY: 0, Width: 76, Height: 84}
	icons := []DesktopIcon{{Index: 0, X: 0, Y: 0}, {Index: 1, X: 1000, Y: 0}}
	swap := []FenceMove{{Index: 0, X: 1000, Y: 0}, {Index: 1, X: 0, Y: 0}}
	plan := planFenceMoves(icons, swap, grid)
	if plan.Forced != 1 || plan.Detours != 0 || len(plan.Moves) != 2 {
		t.Errorf("硬挪 %d 次、借道 %d 次、共 %d 步，应为 1、0、2", plan.Forced, plan.Detours, len(plan.Moves))
	}
	at, crowded := simulateFencePlan(t, icons, plan, grid)
	endsAtGoals(t, at, swap)
	if crowded != plan.Forced {
		t.Errorf("硬挪 %d 次，挤到 %d 次，应当一样多", plan.Forced, crowded)
	}

	// 格子大小不知道时照原样挪，并如实记成硬挪。
	plan = planFenceMoves(icons, swap, FenceGrid{})
	if plan.Forced != 2 || len(plan.Moves) != 2 {
		t.Errorf("不知道格子大小时：硬挪 %d 次、共 %d 步，应为 2、2", plan.Forced, len(plan.Moves))
	}
}

// 已经在目标上的图标不用挪。
func TestPlanFenceMovesSkipsIconsAlreadyInPlace(t *testing.T) {
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 22, OriginY: 2, Width: 1280, Height: 704}
	icons := []DesktopIcon{{Index: 0, X: 22, Y: 2}, {Index: 1, X: 500, Y: 400}, {Index: 2, X: 98, Y: 2}}
	plan := planFenceMoves(icons, []FenceMove{{Index: 0, X: 22, Y: 2}, {Index: 1, X: 150, Y: 86}}, grid)
	if len(plan.Moves) != 1 || plan.Moves[0].Index != 1 {
		t.Errorf("只该挪 #1，实际是 %v", plan.Moves)
	}
	// 目标位置和现在的位置差一点点的（比如系统自己吸了一下网格）还是要挪。
	plan = planFenceMoves(icons, []FenceMove{{Index: 2, X: 98, Y: 6}}, grid)
	if len(plan.Moves) != 1 {
		t.Errorf("差一点也该挪到准确位置，实际是 %v", plan.Moves)
	}
}

// 整理这 144 个图标（以及它们的各种打乱）：不管原来怎么摆，执行计划时没有一步会落到别人占着的位置上，最后都到位。
func TestPlanFenceMovesNeverCrowdsAnotherIcon(t *testing.T) {
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 22, OriginY: 2, Width: 1920, Height: 1032}
	cell := func(n int) (int, int) { return 22 + (n%12)*76, 2 + (n/12)*84 }
	cases := [][]DesktopIcon{makeIcons(map[string]int{"shortcut": 100, "folder": 20, "file": 14, "system": 10})}
	// 竖着排、右下角堆满、随机打乱，各来几份。
	columnMajor := makeIcons(map[string]int{"shortcut": 100, "folder": 20, "file": 14, "system": 10})
	for n := range columnMajor {
		columnMajor[n].X, columnMajor[n].Y = 22+(n/12)*76, 2+(n%12)*84
	}
	cases = append(cases, columnMajor)
	random := rand.New(rand.NewSource(20261222))
	for round := 0; round < 12; round++ {
		icons := makeIcons(map[string]int{"shortcut": 30 + random.Intn(120), "folder": random.Intn(30), "file": random.Intn(30), "system": 2 + random.Intn(8)})
		for n := range icons {
			icons[n].X, icons[n].Y = cell(random.Intn(300))
		}
		cases = append(cases, icons)
	}
	for ci, icons := range cases {
		// 随机打乱时可能有两个图标落在同一格：真桌面上不会这样，留一个就好。
		seen := map[[2]int]bool{}
		unique := icons[:0]
		for _, icon := range icons {
			if key := [2]int{icon.X, icon.Y}; !seen[key] {
				seen[key] = true
				unique = append(unique, icon)
			}
		}
		icons = unique
		for i := range icons {
			icons[i].Index = i
		}
		layout := layoutDesktopFences(icons, grid, 5)
		plan := planFenceMoves(icons, layout.Moves, grid)
		if plan.Forced != 0 {
			t.Errorf("第 %d 份：桌面明明有空位，却硬挪了 %d 次", ci, plan.Forced)
		}
		if len(plan.Moves) > 2*len(icons) {
			t.Errorf("第 %d 份：%d 个图标挪了 %d 步，太多", ci, len(icons), len(plan.Moves))
		}
		at, crowded := simulateFencePlan(t, icons, plan, grid)
		endsAtGoals(t, at, layout.Moves)
		if crowded != 0 {
			t.Errorf("第 %d 份：挤到了 %d 次别的图标", ci, crowded)
		}
	}
}

// 恢复时给挡路的新图标让位：整理之后才存到桌面上的图标不在备份里，本来不动，可它正好压着别人原来的位置。
// 不先挪开的话，planFenceMoves 会把图标硬挪到它身上（它只看还要动的图标），桌面上后面的一串都会被挤走。
func TestParkFenceBlockersMovesANewcomerAside(t *testing.T) {
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 22, OriginY: 2, Width: 1280, Height: 704}
	icons := []DesktopIcon{
		{Index: 0, Name: "甲", X: 300, Y: 300},
		{Index: 1, Name: "乙", X: 98, Y: 2},
		{Index: 2, Name: "新文件", X: 22, Y: 2},
	}
	// 甲要回到 (22,2)，那里压着整理之后才存下来的「新文件」；乙已经在原位。
	moves := []FenceMove{{Index: 0, X: 22, Y: 2}, {Index: 1, X: 98, Y: 2}}
	parked := parkFenceBlockers(icons, moves, grid)
	if len(parked) != 1 || parked[0].Index != 2 {
		t.Fatalf("应当只给「新文件」排一步挪动，实际是 %v", parked)
	}
	// 让开的位置是网格上的空格子：没有图标占着，也不是谁的目的地。
	if x, y := parked[0].X, parked[0].Y; (x-grid.OriginX)%grid.SpacingX != 0 || (y-grid.OriginY)%grid.SpacingY != 0 || x < 0 || y < 0 {
		t.Errorf("让开的位置 (%d,%d) 不在网格上", x, y)
	}
	for _, at := range append(append([]DesktopIcon(nil), icons...), DesktopIcon{X: 22, Y: 2}, DesktopIcon{X: 98, Y: 2}) {
		if fenceRectsOverlap(parked[0].X, parked[0].Y, grid.SpacingX, grid.SpacingY, at.X, at.Y, grid.SpacingX, grid.SpacingY) {
			t.Errorf("让开的位置 (%d,%d) 和 (%d,%d) 重叠", parked[0].X, parked[0].Y, at.X, at.Y)
		}
	}
	// 先让路，再回原位；没有一步是硬挪。
	plan := planFenceMoves(icons, append(moves, parked...), grid)
	if plan.Forced != 0 || len(plan.Moves) != 2 || plan.Moves[0].Index != 2 || plan.Moves[1].Index != 0 {
		t.Fatalf("排出来的顺序不对：%+v", plan)
	}
	if at, crowded := simulateFencePlan(t, icons, plan, grid); crowded != 0 || at[0].X != 22 || at[0].Y != 2 || at[2].X != parked[0].X || at[2].Y != parked[0].Y {
		t.Errorf("执行之后：挤到 %d 次，位置 %v", crowded, at)
	}
	// 没人挡路时什么都不用排；不知道格子多大时也不排。
	if parked := parkFenceBlockers(icons[:2], moves, grid); len(parked) != 0 {
		t.Errorf("没人挡路却排了 %v", parked)
	}
	if parked := parkFenceBlockers(icons, moves, FenceGrid{}); len(parked) != 0 {
		t.Errorf("不知道格子多大却排了 %v", parked)
	}
	// 整理之后桌面上挤得满满当当、找不出空位时，只好不排（后面的硬挪照旧，不会卡死）。
	full := []DesktopIcon{}
	for n := 0; n < 12; n++ {
		full = append(full, DesktopIcon{Index: n, X: 22 + (n%4)*76, Y: 2 + (n/4)*84})
	}
	grid.Width, grid.Height = 22+4*76, 2+3*84
	// #11 待在 (250,170) 不动，#0 的目的地正是那里。
	if parked := parkFenceBlockers(full, []FenceMove{{Index: 0, X: 250, Y: 170}}, grid); len(parked) != 0 {
		t.Errorf("没有空位时不该排让路：%v", parked)
	}
}

// countFenceStrays：整理完都在自己那个格子里；新存到桌面上的、被拖出格子的、放错了格子的都算掉在外面。
func TestCountFenceStrays(t *testing.T) {
	grid := FenceGrid{SpacingX: 76, SpacingY: 84, OriginX: 22, OriginY: 2, Width: 1280, Height: 704}
	icons := []DesktopIcon{
		{Index: 0, Name: "甲", Kind: "shortcut", X: 300, Y: 300},
		{Index: 1, Name: "乙", Kind: "shortcut", X: 98, Y: 2},
		{Index: 2, Name: "文件夹", Kind: "folder", X: 500, Y: 400},
	}
	layout := layoutDesktopFences(icons, grid, 5)
	for i, move := range layout.Moves {
		icons[i].X, icons[i].Y = move.X, move.Y
	}
	if stray := countFenceStrays(layout.Specs, icons, grid); stray != 0 {
		t.Errorf("刚整理完却有 %d 个掉在外面", stray)
	}
	// 整理之后新存到桌面上的文件。
	newcomer := append(append([]DesktopIcon(nil), icons...), DesktopIcon{Index: 3, Name: "新文件", Kind: "file", X: 22, Y: 600})
	if stray := countFenceStrays(layout.Specs, newcomer, grid); stray != 1 {
		t.Errorf("新文件不在格子里，应当算 1 个，得到 %d", stray)
	}
	// 快捷方式被拖进了文件夹的格子：在格子里，但在别人的格子里。
	misplaced := append([]DesktopIcon(nil), icons...)
	misplaced[0].X, misplaced[0].Y = icons[2].X+76, icons[2].Y
	if stray := countFenceStrays(layout.Specs, misplaced, grid); stray != 1 {
		t.Errorf("放错了格子的应当算 1 个，得到 %d", stray)
	}
	if stray := countFenceStrays(nil, icons, grid); stray != len(icons) {
		t.Errorf("没有格子时每个图标都算掉在外面")
	}
}
