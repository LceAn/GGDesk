//go:build windows

package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// 结构体的布局必须和 SDK 的 pack(1) 一致，否则 Everything 读到的查询是错的、我们读到的结果是乱的。
func TestEverythingIPCStructLayout(t *testing.T) {
	if got := unsafe.Sizeof(everythingQuery2{}); got != 28 {
		t.Fatalf("everythingQuery2 = %d 字节, want 28", got)
	}
	if got := unsafe.Sizeof(everythingItem2{}); got != 8 {
		t.Fatalf("everythingItem2 = %d 字节, want 8", got)
	}
	if got := unsafe.Sizeof(everythingList2{}); got != 20 {
		t.Fatalf("everythingList2 = %d 字节, want 20", got)
	}
	// COPYDATASTRUCT：ULONG_PTR + DWORD + （x64 上的填充）+ PVOID。
	want := uintptr(12)
	if unsafe.Sizeof(uintptr(0)) == 8 {
		want = 24
	}
	if got := unsafe.Sizeof(copyDataStruct{}); got != want {
		t.Fatalf("copyDataStruct = %d 字节, want %d", got, want)
	}
}

// QUERY2 从 Everything 1.4.1 起才有；版本号是 major.minor.revision。
func TestEverythingSupportsQuery2(t *testing.T) {
	supported := [][3]int{{1, 4, 1}, {1, 4, 1 + 1}, {1, 5, 0}, {2, 0, 0}}
	for _, v := range supported {
		if !everythingSupportsQuery2(v[0], v[1], v[2]) {
			t.Fatalf("%d.%d.%d 应当支持", v[0], v[1], v[2])
		}
	}
	for _, v := range [][3]int{{0, 0, 0}, {1, 4, 0}, {1, 3, 9}, {0, 9, 9}} {
		if everythingSupportsQuery2(v[0], v[1], v[2]) {
			t.Fatalf("%d.%d.%d 不该算支持", v[0], v[1], v[2])
		}
	}
}

type everythingTestItem struct {
	name, path string
	flags      uint32
	modified   uint64
	run        uint32
}

// buildEverythingReply 照 SDK 的布局手工拼一份回复：20 字节的头、每项 8 字节，后面依次是各项的数据。
func buildEverythingReply(items []everythingTestItem) []byte {
	buf := make([]byte, int(unsafe.Sizeof(everythingList2{}))+len(items)*int(unsafe.Sizeof(everythingItem2{})))
	for i, item := range items {
		at := int(unsafe.Sizeof(everythingList2{})) + i*int(unsafe.Sizeof(everythingItem2{}))
		binary.LittleEndian.PutUint32(buf[at:], item.flags)
		binary.LittleEndian.PutUint32(buf[at+4:], uint32(len(buf)))
		data := appendEverythingString(nil, item.name)
		data = appendEverythingString(data, item.path)
		data = binary.LittleEndian.AppendUint64(data, item.modified)
		data = binary.LittleEndian.AppendUint32(data, item.run)
		buf = append(buf, data...)
	}
	binary.LittleEndian.PutUint32(buf[0:], uint32(len(items)))
	binary.LittleEndian.PutUint32(buf[4:], uint32(len(items)))
	binary.LittleEndian.PutUint32(buf[12:], everythingRequestName|everythingRequestPath|everythingRequestModified|everythingRequestRunCount)
	return buf
}

// appendEverythingString 写「DWORD 字符数 + UTF-16 + NUL」的一段。
func appendEverythingString(data []byte, text string) []byte {
	units := syscall.StringToUTF16(text) // 自带结尾的 NUL
	data = binary.LittleEndian.AppendUint32(data, uint32(len(units)-1))
	for _, unit := range units {
		data = binary.LittleEndian.AppendUint16(data, unit)
	}
	return data
}

// 解析回复：名称、路径拼成完整路径，标志认出文件夹和磁盘根，修改时间和运行次数读得出来。
func TestParseEverythingReply(t *testing.T) {
	reply := buildEverythingReply([]everythingTestItem{
		{name: "C:", flags: everythingFlagDrive},
		{name: "年度 总结.xlsx", path: `C:\Users\测试\文档`, modified: 133000000000000000, run: 7},
		{name: "src", path: `I:\github\GGDesk\go-client`, flags: everythingFlagFolder},
	})
	hits, total, err := parseEverythingReply(reply)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(hits) != 3 {
		t.Fatalf("total = %d, hits = %d, want 3 / 3", total, len(hits))
	}
	want := []FileHit{
		{Name: "C:", Full: "C:", IsDrive: true},
		{Name: "年度 总结.xlsx", Path: `C:\Users\测试\文档`, Full: `C:\Users\测试\文档\年度 总结.xlsx`, Modified: 133000000000000000, RunCount: 7},
		{Name: "src", Path: `I:\github\GGDesk\go-client`, Full: `I:\github\GGDesk\go-client\src`, IsFolder: true},
	}
	for i := range want {
		if hits[i] != want[i] {
			t.Fatalf("hits[%d] = %+v, want %+v", i, hits[i], want[i])
		}
	}

	// 数据不完整：连头都放不下。
	for _, bad := range [][]byte{nil, {1, 2, 3}, make([]byte, 19)} {
		if _, _, err := parseEverythingReply(bad); err == nil || !strings.Contains(err.Error(), "不完整") {
			t.Fatalf("parseEverythingReply(%d 字节) = %v, want 不完整", len(bad), err)
		}
	}
	// 末尾被截掉：前面完整的几项照常解析，坏掉的那项起不再信。
	if got, _, err := parseEverythingReply(reply[:len(reply)-7]); err != nil || len(got) != 2 {
		t.Fatalf("截断的回复：hits = %d, err = %v, want 2 / nil", len(got), err)
	}
	// 声称的条数比数据多：只读放得下的。
	lying := append([]byte{}, reply...)
	binary.LittleEndian.PutUint32(lying[4:], 99)
	if got, _, err := parseEverythingReply(lying); err != nil || len(got) != 3 {
		t.Fatalf("条数虚报：hits = %d, err = %v, want 3 / nil", len(got), err)
	}
	if got, _, err := parseEverythingReply(nil); err == nil || got != nil {
		t.Fatalf("空回复 = %v, %v", got, err)
	}
}

func TestReadEverythingStringRejectsBadData(t *testing.T) {
	data := appendEverythingString(nil, "ab") // 4 字节长度 + a b + NUL = 12 字节
	if text, next, ok := readEverythingString(data, 0); !ok || text != "ab" || next != len(data) {
		t.Fatalf("readEverythingString = %q, %d, %v", text, next, ok)
	}
	for _, offset := range []int{-1, 1, len(data), len(data) + 100} {
		if _, _, ok := readEverythingString(data, offset); ok {
			t.Fatalf("偏移 %d 越界却读成功了", offset)
		}
	}
	// 字符数超出数据、结尾不是 NUL，都当坏数据处理。
	huge := append([]byte{0xFF, 0xFF, 0xFF, 0x7F}, data[4:]...)
	if _, _, ok := readEverythingString(huge, 0); ok {
		t.Fatal("字符数超出数据却读成功了")
	}
	noNul := append([]byte{}, data...)
	noNul[len(noNul)-1] = 1
	if _, _, ok := readEverythingString(noNul, 0); ok {
		t.Fatal("结尾没有 NUL 却读成功了")
	}
	for _, read := range []func([]byte, int) (uint32, int, bool){readEverythingUint32} {
		if _, _, ok := read(data, len(data)-3); ok {
			t.Fatal("不够 4 字节却读成功了")
		}
	}
	if _, _, ok := readEverythingUint64(data, len(data)-7); ok {
		t.Fatal("不够 8 字节却读成功了")
	}
}

// fileHitFromEverything：磁盘根没有路径；路径已经带分隔符的不重复加。
func TestFileHitFromEverything(t *testing.T) {
	cases := []struct {
		name, path string
		flags      uint32
		want       string
	}{
		{"C:", "", everythingFlagFolder | everythingFlagDrive, "C:"},
		{"a.txt", `C:\dir`, 0, `C:\dir\a.txt`},
		{"a.txt", `C:\dir\`, 0, `C:\dir\a.txt`},
		{"share", `\\server\share`, everythingFlagFolder, `\\server\share\share`},
	}
	for _, c := range cases {
		if got := fileHitFromEverything(c.name, c.path, c.flags, 0, 0); got.Full != c.want {
			t.Fatalf("%q + %q = %q, want %q", c.path, c.name, got.Full, c.want)
		}
	}
}

// everythingIPCWindow 返回 Everything 的 IPC 窗口；没在运行时为 0。
func everythingIPCWindow() uintptr {
	class, err := syscall.UTF16PtrFromString(everythingIPCClass)
	if err != nil {
		return 0
	}
	window, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(class)), 0)
	return window
}

// 对真实运行着的 Everything 查一次：查的就是这个测试程序自己。找回来的路径、名称和磁盘上一致，
// 等于把查询的拼法和回复的解析整体验证了一遍（哪个字段错位，结果都对不上）。
func TestEverythingLiveQueryFindsThisBinary(t *testing.T) {
	if everythingIPCWindow() == 0 {
		t.Skip("Everything 没有在运行")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if hits, total, err := everythingSearch(filepath.Base(exe), 50); err != nil {
		t.Fatalf("everythingSearch: %v", err)
	} else {
		if total < 1 || len(hits) < 1 {
			t.Fatalf("没有找到 %s（total = %d, %d 个候选）", exe, total, len(hits))
		}
		self := -1
		for i, hit := range hits {
			if strings.EqualFold(hit.Full, exe) {
				self = i
			}
			// 每个候选都像模像样：有名字，完整路径是绝对的。
			if hit.Name == "" || (!hit.IsDrive && !strings.Contains(hit.Full, `:\`) && !strings.HasPrefix(hit.Full, `\\`)) {
				t.Fatalf("候选 %d 不像一条路径：%+v", i, hit)
			}
			if hit.Path != "" && !strings.HasSuffix(hit.Path, hit.Name) && !strings.EqualFold(hit.Full, hit.Path+`\`+hit.Name) {
				t.Fatalf("候选 %d 的路径和名称拼不回去：%+v", i, hit)
			}
		}
		if self < 0 {
			t.Fatalf("结果里没有 %s：%v", exe, hitNames(hits))
		}
		got := hits[self]
		info, err := os.Stat(exe)
		if err != nil {
			t.Fatal(err)
		}
		wantModified := uint64(info.ModTime().UnixNano()/100 + 116444736000000000)
		if diff := int64(got.Modified) - int64(wantModified); diff < -20_000_000 || diff > 20_000_000 {
			t.Fatalf("修改时间 = %d, want 约 %d（差 %d 个 100 纳秒）", got.Modified, wantModified, diff)
		}
		if got.Path != filepath.Dir(exe) || got.Name != filepath.Base(exe) || got.IsFolder || got.IsDrive {
			t.Fatalf("self = %+v, want path %q name %q（文件）", got, filepath.Dir(exe), filepath.Base(exe))
		}
	}
}

// 新建的文件夹过一会儿才会进 Everything 的索引；最多等 10 秒，等不到就跳过（比如这台机器的索引排除了临时目录）。
func TestEverythingLiveQueryFindsFolderAndChinese(t *testing.T) {
	if everythingIPCWindow() == 0 {
		t.Skip("Everything 没有在运行")
	}
	probe, err := os.MkdirTemp("", "ggdesk-文件搜索-probe-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(probe) })
	folder := filepath.Base(probe)
	hits, _, err := everythingSearch(folder, 50)
	for deadline := time.Now().Add(10 * time.Second); ; {
		if err != nil {
			t.Fatalf("everythingSearch(%q): %v", folder, err)
		}
		if len(hits) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Skipf("Everything 还没有索引到 %q", probe)
		}
		time.Sleep(300 * time.Millisecond)
		hits, _, err = everythingSearch(folder, 50)
	}
	if len(hits) != 1 || hits[0].Full != probe || !hits[0].IsFolder || hits[0].IsDrive {
		t.Fatalf("folder = %+v (len %d), want %q（文件夹）", hits, len(hits), probe)
	}
	// 多个词（空格分开是要同时满足）、中文：搜「文件搜索 probe」也找得到同一个文件夹。
	hits, _, err = everythingSearch("文件搜索 probe", 50)
	if err != nil {
		t.Fatalf("everythingSearch(多词): %v", err)
	}
	found := false
	for _, hit := range hits {
		if hit.Full == probe {
			found = true
		}
	}
	if !found {
		t.Fatalf("多词搜索没有找到 %q：%v", probe, hitNames(hits))
	}
}

// SearchFiles 走真实后端：最贴近的排在最前。
func TestSearchFilesThroughEverything(t *testing.T) {
	if everythingIPCWindow() == 0 {
		t.Skip("Everything 没有在运行")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	result, err := (&App{}).SearchFiles(filepath.Base(exe), 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) == 0 || len(result.Items) > 6 {
		t.Fatalf("len(items) = %d", len(result.Items))
	}
	found := false
	for _, hit := range result.Items {
		if strings.EqualFold(hit.Full, exe) {
			found = true
		}
	}
	if !found {
		t.Fatalf("前 %d 个结果里没有 %s：%v", len(result.Items), exe, hitNames(result.Items))
	}
}

// 同时发好几个查询互不干扰：回复各回各的，数据不串。查的都是系统目录里就有的文件，排序后第一个就是同名的那个。
func TestEverythingConcurrentQueries(t *testing.T) {
	if everythingIPCWindow() == 0 {
		t.Skip("Everything 没有在运行")
	}
	queries := []string{"notepad.exe", "cmd.exe", "explorer.exe", "calc.exe", "hal.dll", "kernel32.dll"}
	var wg sync.WaitGroup
	errs := make([]error, len(queries))
	for i, query := range queries {
		wg.Add(1)
		go func(i int, query string) {
			defer wg.Done()
			result, err := (&App{}).SearchFiles(query, 3)
			if err == nil && (len(result.Items) == 0 || !strings.EqualFold(result.Items[0].Name, query)) {
				t.Errorf("%q 的第一个结果不是同名的那个：%v", query, hitNames(result.Items))
			}
			errs[i] = err
		}(i, query)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("%q: %v", queries[i], err)
		}
	}
}

// 匹配很多的时候（cmd.exe 在这台机器上有几十上百个同名的和更多名字里带着它的），Everything 按名称升序
// 只给前几百个，真正的 cmd.exe 未必在里面：截断了就再精确查一遍同名文件，排在最前。
func TestEverythingLiveTruncatedResultsGetExactMatchesFirst(t *testing.T) {
	if everythingIPCWindow() == 0 {
		t.Skip("Everything 没有在运行")
	}
	// 挑一个在这台机器上匹配数超过候选上限的常见文件名（开发机上 package.json、license.txt 到处都是）。
	query := ""
	for _, candidate := range []string{"package.json", "license.txt", "index.html", "config.json", "readme.txt", "manifest.json", "cmd.exe", "readme"} {
		hits, total, err := everythingSearch(candidate, fileSearchCandidates)
		if err != nil {
			t.Fatalf("everythingSearch(%q): %v", candidate, err)
		}
		if total > len(hits) {
			query = candidate
			break
		}
	}
	if query == "" {
		t.Skip("这台机器上这些常见文件名都匹配不到几百个，验不了精确补查")
	}
	{
		hits, total, err := everythingSearch(query, fileSearchCandidates)
		if err != nil {
			t.Fatalf("everythingSearch(%q): %v", query, err)
		}
		exact := 0
		for _, hit := range hits {
			if strings.EqualFold(hit.Name, query) {
				exact++
			}
		}
		if exact == 0 || !strings.EqualFold(hits[0].Name, query) {
			t.Fatalf("%q：候选 %d 个（共 %d），同名的一个都没有或不排在最前：%v", query, len(hits), total, hitNames(hits[:min(5, len(hits))]))
		}
	}
	if exact, _, err := everythingSearch("wholefilename:cmd.exe", 50); err != nil || len(exact) == 0 {
		t.Fatalf("精确查询本身失败：%d, %v", len(exact), err)
	} else {
		for _, hit := range exact {
			if !strings.EqualFold(hit.Name, "cmd.exe") {
				t.Fatalf("精确查询里混进了别的名字：%+v", hit)
			}
		}
	}
	// 带空格或 Everything 语法的搜索词不做精确补查：交给 Everything 自己的语法。
	for _, search := range []string{"annual report", "cmd*", "path:windows", "a|b", "ext:txt;"} {
		if exactNamePhaseApplies(search) {
			t.Fatalf("exactNamePhaseApplies(%q) = true", search)
		}
	}
	for _, search := range []string{"cmd.exe", "年度总结.xlsx", "readme"} {
		if !exactNamePhaseApplies(search) {
			t.Fatalf("exactNamePhaseApplies(%q) = false", search)
		}
	}
}

// prependUniqueHits：精确的排前面，后面已有的不重复。
func TestPrependUniqueHits(t *testing.T) {
	exact := []FileHit{{Name: "cmd.exe", Full: `C:\Windows\System32\cmd.exe`}, {Name: "cmd.exe", Full: `C:\x\cmd.exe`}}
	hits := []FileHit{{Name: "apollocmd.exe", Full: `C:\y\apollocmd.exe`}, {Name: "CMD.EXE", Full: `c:\X\CMD.EXE`}}
	merged := prependUniqueHits(exact, hits)
	if len(merged) != 3 || merged[0].Full != exact[0].Full || merged[2].Full != hits[0].Full {
		t.Fatalf("merged = %v", merged)
	}
	if got := prependUniqueHits(nil, hits); len(got) != len(hits) {
		t.Fatalf("没有精确结果时原样返回：%v", got)
	}
}
