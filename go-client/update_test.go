package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeGitHub 模拟 GitHub：发布接口和附件下载。
type fakeGitHub struct {
	server  *httptest.Server
	status  int               // /releases/latest 的状态码
	files   map[string][]byte // 附件路径 → 内容
	release githubRelease
	ua      string
}

// nextReleaseTag 是模拟的「比当前版本新一版」的标签：跟着 appVersion 走（1.8.0 → v1.9.0），
// 发版改了 appVersion 之后这些测试不用跟着改。
func nextReleaseTag() string {
	parts := strings.Split(appVersion, ".")
	if len(parts) != 3 {
		return "v99.0.0"
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil {
		return "v99.0.0"
	}
	return "v" + parts[0] + "." + strconv.Itoa(minor+1) + ".0"
}

func newFakeGitHub(t *testing.T, program, checksum []byte) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{status: http.StatusOK, files: map[string][]byte{"/download/GGDeskGo.exe": program, "/download/GGDeskGo.exe.sha256": checksum}}
	tag := nextReleaseTag()
	f.release = githubRelease{
		TagName: tag, Name: "更快一点", Body: "## 改了什么\n- 修了一些问题", HTMLURL: "https://github.com/LceAn/GGDesk/releases/tag/" + tag,
		PublishedAt: "2027-01-01T00:00:00Z",
		Assets: []githubAsset{
			{Name: "GGDeskGo.exe", Size: int64(len(program)), BrowserDownloadURL: "/download/GGDeskGo.exe"},
			{Name: "GGDeskGo.exe.sha256", Size: int64(len(checksum)), BrowserDownloadURL: "/download/GGDeskGo.exe.sha256"},
		},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		f.ua = r.Header.Get("User-Agent")
		if f.status != http.StatusOK {
			w.WriteHeader(f.status)
			return
		}
		_ = json.NewEncoder(w).Encode(f.release)
	})
	mux.HandleFunc("/download/", func(w http.ResponseWriter, r *http.Request) {
		data, ok := f.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	})
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	for i := range f.release.Assets {
		f.release.Assets[i].BrowserDownloadURL = f.server.URL + f.release.Assets[i].BrowserDownloadURL
	}
	return f
}

// fakeProgram 造一个长得像 Windows 可执行程序的文件：MZ 开头，e_lfanew 指的位置上是 PE 签名。
func fakeProgram(fill byte) []byte {
	data := make([]byte, 4096)
	data[0], data[1] = 'M', 'Z'
	data[60] = 0x80
	copy(data[0x80:], []byte{'P', 'E', 0, 0})
	for i := 0x88; i < len(data); i++ {
		data[i] = fill
	}
	return data
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// sha256File 是发布时附带的那个校验文件的内容：<十六进制>  文件名。
func sha256File(data []byte) []byte {
	return []byte(sha256Hex(data) + "  GGDeskGo.exe\n")
}

// updateRig 把更新功能接到假的 GitHub 上，程序目录换成临时目录，事件和「检查过」只记下来。
type updateRig struct {
	app     *App
	github  *fakeGitHub
	dir     string
	mu      sync.Mutex
	events  []string
	checked []time.Time
}

func newUpdateRig(t *testing.T, program, checksum []byte) *updateRig {
	t.Helper()
	rig := &updateRig{github: newFakeGitHub(t, program, checksum), app: &App{}}
	rig.dir = t.TempDir()
	originalClient, originalDir, originalEmit, originalNote, originalURL := updateHTTPClient, updateStagingDir, emitUpdateEvent, noteUpdateChecked, updateReleaseURL
	t.Cleanup(func() {
		updateHTTPClient, updateStagingDir, emitUpdateEvent, noteUpdateChecked, updateReleaseURL = originalClient, originalDir, originalEmit, originalNote, originalURL
	})
	updateHTTPClient = rig.github.server.Client()
	updateReleaseURL = rig.github.server.URL + "/releases/latest"
	updateStagingDir = func() string { return rig.dir }
	emitUpdateEvent = func(_ context.Context, event string, payload any) {
		rig.mu.Lock()
		defer rig.mu.Unlock()
		if progress, ok := payload.(UpdateProgress); ok {
			rig.events = append(rig.events, event+":"+progress.Stage)
			return
		}
		rig.events = append(rig.events, event)
	}
	noteUpdateChecked = func(_ *App, when time.Time) {
		rig.mu.Lock()
		defer rig.mu.Unlock()
		rig.checked = append(rig.checked, when)
	}
	return rig
}

func TestParseAndCompareReleaseVersions(t *testing.T) {
	for text, want := range map[string]bool{"v1.7.0": true, "1.7": true, "V2.0.0-beta.1": true, "1.2.3.4": true, "v1.02": false, "x": false, "": false, "v1.7.0-": false, "1.2.3.4.5": false, "v-1.0": false} {
		if _, got := parseReleaseVersion(text); got != want {
			t.Errorf("parseReleaseVersion(%q) 能不能解析 = %v，应为 %v", text, got, want)
		}
	}
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.8.0", "v1.7.0", 1}, {"1.7.0", "v1.7.0", 0}, {"1.7", "1.7.0", 0}, {"1.7.10", "1.7.9", 1}, {"1.7.0.1", "1.7.0", 1},
		{"v0.9", "1.0", -1}, {"1.7.0", "1.7.0-beta.2", 1}, {"1.7.0-beta.2", "1.7.0", -1}, {"1.7.0-beta.2", "1.7.0-beta.10", -1},
		{"1.7.0-beta.2", "1.7.0-rc.1", -1}, {"1.7.0-alpha", "1.7.0-alpha.1", -1}, {"1.7.0-2", "1.7.0-10", -1}, {"1.7.0-rc.1", "1.7.0-rc.1", 0},
	}
	for _, c := range cases {
		a, aOK := parseReleaseVersion(c.a)
		b, bOK := parseReleaseVersion(c.b)
		if !aOK || !bOK {
			t.Fatalf("%q / %q 解析不了", c.a, c.b)
		}
		if got := compareReleaseVersions(a, b); got != c.want {
			t.Errorf("compare(%s, %s) = %d，应为 %d", c.a, c.b, got, c.want)
		}
		if back := compareReleaseVersions(b, a); back != -c.want {
			t.Errorf("compare(%s, %s) = %d，应当和反过来相反（%d）", c.b, c.a, back, -c.want)
		}
	}
}

func TestUpdateInfoFor(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.Local)
	release := func(tag string, assets int) *githubRelease {
		r := &githubRelease{TagName: tag, Body: "notes", HTMLURL: "https://github.com/LceAn/GGDesk/releases/tag/" + tag}
		for i := 0; i < assets; i++ {
			r.Assets = append(r.Assets, githubAsset{Name: updateAssetName, Size: 1234})
		}
		return r
	}
	if info := updateInfoFor(release("v99.0.0", 1), now); !info.HasUpdate || info.Latest != "99.0.0" || info.Current != appVersion || info.AssetSize != 1234 || info.Notes != "notes" || info.CheckedAt != now.Format(time.DateTime) {
		t.Errorf("更新的版本没认出来：%+v", info)
	}
	if info := updateInfoFor(release("v"+appVersion, 1), now); info.HasUpdate {
		t.Errorf("同一个版本不该算有更新：%+v", info)
	}
	if info := updateInfoFor(release("v0.0.1", 1), now); info.HasUpdate {
		t.Errorf("更旧的版本不该算有更新：%+v", info)
	}
	if info := updateInfoFor(release("nightly", 1), now); info.HasUpdate {
		t.Errorf("标签不是版本号不该算有更新：%+v", info)
	}
	// 有更新但没有 GGDeskGo.exe 可下：不算（界面上就没有「下载并安装」可点）。
	if info := updateInfoFor(release("v99.0.0", 0), now); info.HasUpdate {
		t.Errorf("没有可下载文件的版本不该算有更新：%+v", info)
	}
}

func TestCheckForUpdateOverHTTP(t *testing.T) {
	program := fakeProgram(0x11)
	rig := newUpdateRig(t, program, sha256File(program))
	info, err := rig.app.CheckForUpdate()
	if err != nil {
		t.Fatal(err)
	}
	next := strings.TrimPrefix(nextReleaseTag(), "v")
	if !info.HasUpdate || info.Latest != next || info.Title != "更快一点" || info.PageURL != "https://github.com/LceAn/GGDesk/releases/tag/v"+next {
		t.Errorf("检查结果不对：%+v", info)
	}
	if len(rig.checked) != 1 || rig.github.ua != "GGDesk/"+appVersion {
		t.Errorf("检查过的时间没记（%v），或者请求没带 User-Agent（%q）", rig.checked, rig.github.ua)
	}
	// 还没下载就想装：说清楚。
	if err := rig.app.InstallUpdate(); !errors.Is(err, errUpdateNotStaged) {
		t.Errorf("没下载过就装，应当报「还没下载好」，得到 %v", err)
	}

	// 接口出各种岔子时的话。
	for status, want := range map[int]string{http.StatusNotFound: "还没有发布过版本", http.StatusForbidden: "限流", http.StatusBadGateway: "502"} {
		rig.github.status = status
		if _, err := rig.app.CheckForUpdate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("GitHub 返回 %d 时应当说「%s」，得到 %v", status, want, err)
		}
	}
	rig.github.status = http.StatusOK
	updateHTTPClient = &http.Client{Transport: failingTransport{}}
	if _, err := rig.app.CheckForUpdate(); err == nil || !strings.Contains(err.Error(), "连不上") {
		t.Errorf("连不上 GitHub 时应当说连不上，得到 %v", err)
	}
}

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("no route to host")
}

func TestDownloadUpdateVerifiesChecksum(t *testing.T) {
	program := fakeProgram(0x22)
	rig := newUpdateRig(t, program, sha256File(program))
	info, err := rig.app.DownloadUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if !info.HasUpdate || info.Latest != strings.TrimPrefix(nextReleaseTag(), "v") {
		t.Errorf("下载的结果里应当带着版本信息：%+v", info)
	}
	staged := filepath.Join(rig.dir, "GGDeskGo.exe.new")
	data, err := os.ReadFile(staged)
	if err != nil || !bytes.Equal(data, program) {
		t.Fatalf("下载好的文件不对：%v", err)
	}
	if rig.app.stagedUpdate() == nil || !rig.app.GetUpdateState().Staged {
		t.Errorf("下载好之后应当记着「有一份等着装」")
	}
	if _, err := os.Stat(staged + updatePartialSuffix); !os.IsNotExist(err) {
		t.Errorf("半截文件应当在下完之后改名，不该留下 .part")
	}
	if got := rig.events; len(got) < 2 || got[0] != updateProgressEvent+":download" || got[len(got)-1] != updateProgressEvent+":verify" {
		t.Errorf("进度事件是 %v，应当从下载开始、以校验结束", got)
	}
	// 装之前再校验一遍：下载之后文件被动过就不装，并把这份作废。
	if err := os.WriteFile(staged, fakeProgram(0x99), 0755); err != nil {
		t.Fatal(err)
	}
	if err := rig.app.InstallUpdate(); !errors.Is(err, errUpdateChecksum) {
		t.Errorf("文件被动过还去装了，得到 %v", err)
	}
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Errorf("对不上的文件应当删掉")
	}
	if rig.app.stagedUpdate() != nil {
		t.Errorf("作废之后不该还记着它")
	}
}

func TestDownloadUpdateRefusesWhatItCannotTrust(t *testing.T) {
	program := fakeProgram(0x33)
	stagedPath := func(rig *updateRig) string { return filepath.Join(rig.dir, "GGDeskGo.exe.new") }

	// 校验值对不上。
	rig := newUpdateRig(t, program, sha256File(fakeProgram(0x34)))
	if _, err := rig.app.DownloadUpdate(); !errors.Is(err, errUpdateChecksum) {
		t.Errorf("校验值对不上应当拒绝，得到 %v", err)
	}
	if _, err := os.Stat(stagedPath(rig)); !os.IsNotExist(err) {
		t.Errorf("对不上的文件不该留着")
	}

	// 没带校验值（附件里没有 .sha256，接口也没给 digest）。
	rig = newUpdateRig(t, program, sha256File(program))
	rig.github.release.Assets = rig.github.release.Assets[:1]
	if _, err := rig.app.DownloadUpdate(); !errors.Is(err, errUpdateNoChecksum) {
		t.Errorf("没有校验值应当拒绝，得到 %v", err)
	}
	// 接口给了 digest 也行（先把上一步记下的那份 release 忘掉，让它重新去问）。
	rig.app.updateRelease = nil
	rig.github.release.Assets[0].Digest = "sha256:" + sha256Hex(program)
	if info, err := rig.app.DownloadUpdate(); err != nil || !info.HasUpdate {
		t.Errorf("接口带 digest 时应当能下载，得到 %+v, %v", info, err)
	}

	// 校验值对得上，但下载下来的不是可执行程序（比如是被劫持后的登录页）。
	page := []byte("<html><body>Sign in to your network</body></html>")
	rig = newUpdateRig(t, page, sha256File(page))
	if _, err := rig.app.DownloadUpdate(); !errors.Is(err, errUpdateNotProgram) {
		t.Errorf("不是可执行程序应当拒绝，得到 %v", err)
	}
	if _, err := os.Stat(stagedPath(rig)); !os.IsNotExist(err) {
		t.Errorf("不是可执行程序的文件不该留着")
	}

	// 没下完：发布页说的大小和实际不一样。
	rig = newUpdateRig(t, program, sha256File(program))
	rig.github.release.Assets[0].Size = int64(len(program)) * 2
	if _, err := rig.app.DownloadUpdate(); err == nil || !strings.Contains(err.Error(), "没有下完") {
		t.Errorf("没下完应当报错，得到 %v", err)
	}
	if _, err := os.Stat(stagedPath(rig) + updatePartialSuffix); !os.IsNotExist(err) {
		t.Errorf("没下完的半截文件不该留着")
	}

	// 发布里没有 GGDeskGo.exe 可下：不算有更新，没什么可下载的。
	rig = newUpdateRig(t, program, sha256File(program))
	rig.github.release.Assets = nil
	if _, err := rig.app.DownloadUpdate(); err == nil || !strings.Contains(err.Error(), "最新版本") {
		t.Errorf("没有可下载的程序时不该让下载，得到 %v", err)
	}

	// 发布的还是现在的版本：没什么可下载的。
	rig = newUpdateRig(t, program, sha256File(program))
	rig.github.release.TagName = "v" + appVersion
	if _, err := rig.app.DownloadUpdate(); err == nil || !strings.Contains(err.Error(), "最新版本") {
		t.Errorf("已经是最新版本却让下载，应当说清楚，得到 %v", err)
	}

	// 下载中断：连接被掐断。
	rig = newUpdateRig(t, program, sha256File(program))
	rig.github.files["/download/GGDeskGo.exe"] = program
	original := updateHTTPClient
	updateHTTPClient = &http.Client{Transport: cutOffTransport{rig.github.server.URL}}
	_ = original
	if _, err := rig.app.DownloadUpdate(); err == nil {
		t.Errorf("下载中断应当报错")
	}
}

// cutOffTransport 只放行发布接口，附件的连接直接掐断。
type cutOffTransport struct{ base string }

func (c cutOffTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if strings.HasPrefix(request.URL.String(), c.base+"/download/") {
		return nil, errors.New("connection reset by peer")
	}
	return http.DefaultTransport.RoundTrip(request)
}

func TestAutoUpdateDue(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		values map[string]string
		want   bool
	}{
		{map[string]string{}, true},
		{map[string]string{settingUpdateCheck: "true"}, true},
		{map[string]string{settingUpdateCheck: "false"}, false},
		{map[string]string{settingUpdateChecked: "abc"}, true},
		{map[string]string{settingUpdateChecked: strconv.FormatInt(now.Add(-23*time.Hour).Unix(), 10)}, false},
		{map[string]string{settingUpdateChecked: strconv.FormatInt(now.Add(-25*time.Hour).Unix(), 10)}, true},
		{map[string]string{settingUpdateCheck: "false", settingUpdateChecked: strconv.FormatInt(now.Add(-100*time.Hour).Unix(), 10)}, false},
	} {
		if got := autoUpdateDue(c.values, now); got != c.want {
			t.Errorf("autoUpdateDue(%v) = %v，应为 %v", c.values, got, c.want)
		}
	}
}

func TestUpdatePageAllowed(t *testing.T) {
	for address, want := range map[string]bool{
		"https://github.com/LceAn/GGDesk/releases/tag/v1.8.0": true,
		"https://api.github.com/LceAn/GGDesk/releases":        true,
		"http://github.com/LceAn/GGDesk/releases/tag/v1.8.0":  false,
		"https://evil.example/LceAn/GGDesk/releases":          false,
		"https://github.com.evil.example/LceAn/GGDesk/x":      false,
		"https://github.com/SomeoneElse/App/releases":         false,
		"https://github.com/LceAn/GGDeskX/releases":           false,
		"file:///C:/Windows/System32/cmd.exe":                 false,
		"":                                                    false,
	} {
		if got := updatePageAllowed(address); got != want {
			t.Errorf("updatePageAllowed(%q) = %v，应为 %v", address, got, want)
		}
	}
}

func TestRemoveStaleUpdateFiles(t *testing.T) {
	rig := newUpdateRig(t, fakeProgram(1), nil)
	stem := filepath.Join(rig.dir, updateAssetName)
	write := func(suffix string, age time.Duration) string {
		path := stem + suffix
		if err := os.WriteFile(path, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(-age)
		_ = os.Chtimes(path, when, when)
		return path
	}
	part := write(updateStagedSuffix+updatePartialSuffix, 0)
	dayOld := write(".update.exe", 26*time.Hour)
	oldNew := stem + updateStagedSuffix
	_ = os.WriteFile(oldNew, []byte("x"), 0644)
	stale := time.Now().Add(-26 * time.Hour)
	_ = os.Chtimes(oldNew, stale, stale)
	logFile := write(".install.log", 26*time.Hour)
	removeStaleUpdateFiles()
	for _, gone := range []string{part, dayOld, oldNew, logFile} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s 是半成品或者放久了的，应当被清掉", filepath.Base(gone))
		}
	}
	// 刚下好不到一小时的 .new 留着（它可能正等着装）。
	fresh := write(updateStagedSuffix, 0)
	removeStaleUpdateFiles()
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("刚下载好的 .new 不该被清掉：%v", err)
	}
}
