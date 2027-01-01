package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// 自动更新（v1.7.0）：看 GitHub Releases 有没有比现在新的版本；有就下载、校验、换掉自己、重新启动。
//
// 发布约定：仓库 LceAn/GGDesk 的 Release，标签是 vX.Y.Z，附件里要有 GGDeskGo.exe 和它的校验值
// （附件 GGDeskGo.exe.sha256，一行十六进制；或者 GitHub 接口给的 digest）。没有校验值的版本不自动安装。
//
// 正在运行的程序改不了内容，但可以改名：安装时让新版本先顶着 GGDeskGo.update.exe 的名字跑起来当「安装器」
// （带 --ggdesk-install），等旧进程退出后把旧程序改名成 GGDeskGo.exe.old、把自己改成 GGDeskGo.exe，
// 再正常启动（带 --ggdesk-cleanup，新版本启动完成后清掉旧文件）。见 runUpdateInstaller。

const (
	updateAssetName      = "GGDeskGo.exe"
	updateChecksumSuffix = ".sha256"
	updateHTTPTimeout    = 20 * time.Second
	updateProgressEvent  = "update:progress"
	updateFoundEvent     = "update:found"
	updateInstalledEvent = "update:installed"

	settingUpdateCheck   = "auto_update_check"
	defaultUpdateCheck   = "true"
	settingUpdateChecked = "auto_update_last_check"

	updateCheckInterval = 24 * time.Hour
	updateStarterDelay  = 15 * time.Second
	updateInstallFlag   = "--ggdesk-install"
	updateCleanupFlag   = "--ggdesk-cleanup"

	updatePartialSuffix  = ".part"
	updateStagedSuffix   = ".new"
	updateInstallerName  = "GGDeskGo.update.exe"
	updateBackupSuffix   = ".old"
	updateInstalledMark  = "GGDeskGo.updated"
	updateInstallerWait  = 30 * time.Second
	updateCleanupDelay   = 8 * time.Second
	updateStaleAge       = time.Hour
	updateProgressStride = 150 * time.Millisecond
)

var (
	errUpdateNoAsset     = errors.New("这个版本的可下载文件里没有 GGDeskGo.exe；请到发布页面手动下载")
	errUpdateNoChecksum  = errors.New("这个版本没有带校验值。为了安全，GGDesk 不自动安装它；请到发布页面手动下载")
	errUpdateChecksum    = errors.New("下载下来的文件和发布页上的校验值对不上，已经删掉。多半是网络出了问题，请重试")
	errUpdateNotProgram  = errors.New("下载下来的不是 Windows 可执行程序，已经删掉；请到发布页面手动下载")
	errUpdateNotStaged   = errors.New("新版本还没有下载好：先点「检查更新」，再点「下载并安装」")
	errUpdateUnsupported = errors.New("这个系统上没有自动更新")
)

// updateReleaseURL 是「最新一个发布」的接口。变量是为了测试能指到假的 GitHub 上。
var updateReleaseURL = "https://api.github.com/repos/LceAn/GGDesk/releases/latest"

var (
	// 下面的包级变量是为了测试能换成不碰 GitHub、不碰真实程序目录的实现。
	fetchLatestRelease = httpLatestRelease
	updateHTTPClient   = &http.Client{Timeout: updateHTTPTimeout}
	updateStagingDir   = executableDir
	emitUpdateEvent    = func(ctx context.Context, event string, payload any) {
		if ctx != nil {
			wailsruntime.EventsEmit(ctx, event, payload)
		}
	}
)

// githubRelease 是 GitHub 的 release 接口返回的内容里用得着的字段。
type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt string        `json:"published_at"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"` // 新一些的 GitHub 接口会带：sha256:…
}

// UpdateInfo 是检查一次更新的结果。
type UpdateInfo struct {
	Current     string `json:"current"`
	Latest      string `json:"latest"` // 发布页上的版本号（不带 v）
	HasUpdate   bool   `json:"hasUpdate"`
	Notes       string `json:"notes"`       // 发布说明（Markdown 原文）
	Title       string `json:"title"`       // 这次发布的小标题
	PageURL     string `json:"pageUrl"`     // 发布页面
	PublishedAt string `json:"publishedAt"` //
	AssetSize   int64  `json:"assetSize"`   // 要下载多大（字节）
	CheckedAt   string `json:"checkedAt"`
}

// UpdateProgress 是下载 / 安装过程中推给界面的进度。
type UpdateProgress struct {
	Stage    string `json:"stage"` // download（下载）/ verify（校验）/ install（换文件并重启）
	Received int64  `json:"received"`
	Total    int64  `json:"total"`
	Message  string `json:"message"`
}

// UpdateState 是「关于」页一打开时要知道的：现在是什么版本、有没有已经下载好还没装的新版本。
type UpdateState struct {
	Current   string `json:"current"`
	Staged    bool   `json:"staged"`
	AutoCheck bool   `json:"autoCheck"`
}

// stagedUpdate 是下载好、校验过、等着装的新版本。
type stagedUpdate struct {
	path string
	sum  string // SHA-256（十六进制）
	size int64
}

func executableDir() string {
	self, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(self)
}

func httpLatestRelease(url string) (*githubRelease, error) {
	return latestReleaseWithContext(context.Background(), url)
}

func latestReleaseWithContext(ctx context.Context, url string) (*githubRelease, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "GGDesk/"+appVersion)
	response, err := updateHTTPClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("连不上 GitHub：%w", err)
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, errors.New("GitHub 仓库里还没有发布过版本")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return nil, errors.New("GitHub 暂时限流了（检查得太频繁），过一会儿再试")
	default:
		return nil, fmt.Errorf("GitHub 返回了 %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("GitHub 的回应没读完：%w", err)
	}
	release := &githubRelease{}
	if err := json.Unmarshal(body, release); err != nil || release.TagName == "" {
		return nil, errors.New("GitHub 返回的内容看不懂")
	}
	return release, nil
}

// releaseVersion 是拆开来的版本号：几段数字，和可能有的预发布标记（v1.7.0-beta.2 的 beta.2）。
type releaseVersion struct {
	numbers []int
	pre     string
}

func parseReleaseVersion(text string) (releaseVersion, bool) {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(text, "v")
	text = strings.TrimPrefix(text, "V")
	main, pre, hasPre := strings.Cut(text, "-")
	if hasPre && strings.TrimSpace(pre) == "" {
		return releaseVersion{}, false
	}
	parts := strings.Split(main, ".")
	if len(parts) > 4 {
		return releaseVersion{}, false
	}
	numbers := make([]int, 0, len(parts))
	for _, part := range parts {
		if len(part) > 1 && part[0] == '0' {
			return releaseVersion{}, false
		}
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 {
			return releaseVersion{}, false
		}
		numbers = append(numbers, number)
	}
	return releaseVersion{numbers: numbers, pre: pre}, true
}

// compareReleaseVersions 比较 two 个版本：a 旧返回 -1，一样返回 0，a 新返回 1。
// 数字一段一段比，缺的那一段当 0（1.7 = 1.7.0）；数字一样时正式版比预发布版新。
func compareReleaseVersions(a, b releaseVersion) int {
	for i := 0; i < len(a.numbers) || i < len(b.numbers); i++ {
		x, y := 0, 0
		if i < len(a.numbers) {
			x = a.numbers[i]
		}
		if i < len(b.numbers) {
			y = b.numbers[i]
		}
		if x != y {
			return cmp.Compare(x, y)
		}
	}
	if a.pre == b.pre {
		return 0
	}
	if a.pre == "" {
		return 1
	}
	if b.pre == "" {
		return -1
	}
	return comparePreRelease(a.pre, b.pre)
}

// comparePreRelease 按 semver 的规矩比预发布标记：一段一段比，纯数字的按大小、排在文字的前面，全都一样时段数多的新。
func comparePreRelease(a, b string) int {
	left, right := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(left) || i < len(right); i++ {
		if i >= len(left) {
			return -1
		}
		if i >= len(right) {
			return 1
		}
		x, xErr := strconv.Atoi(left[i])
		y, yErr := strconv.Atoi(right[i])
		switch {
		case xErr == nil && yErr == nil && x != y:
			return cmp.Compare(x, y)
		case xErr == nil && yErr != nil:
			return -1
		case xErr != nil && yErr == nil:
			return 1
		case left[i] != right[i]:
			return strings.Compare(left[i], right[i])
		}
	}
	return 0
}

func releaseAsset(release *githubRelease, name string) *githubAsset {
	for i := range release.Assets {
		if strings.EqualFold(release.Assets[i].Name, name) {
			return &release.Assets[i]
		}
	}
	return nil
}

// updateInfoFor 拿一次 release 的信息和现在的版本比。标签不是 vX.Y.Z 的样子时不当作有更新。
func updateInfoFor(release *githubRelease, now time.Time) UpdateInfo {
	info := UpdateInfo{
		Current:     appVersion,
		Latest:      strings.TrimPrefix(strings.TrimPrefix(release.TagName, "v"), "V"),
		Notes:       release.Body,
		Title:       release.Name,
		PageURL:     release.HTMLURL,
		PublishedAt: release.PublishedAt,
		CheckedAt:   now.Format(time.DateTime),
	}
	if asset := releaseAsset(release, updateAssetName); asset != nil {
		info.AssetSize = asset.Size
	}
	current, currentOK := parseReleaseVersion(appVersion)
	latest, latestOK := parseReleaseVersion(release.TagName)
	info.HasUpdate = currentOK && latestOK && compareReleaseVersions(latest, current) > 0 && info.AssetSize > 0
	return info
}

// GetUpdateState 报告现在的版本、有没有下载好还没装的新版本、开着没有自动检查。
func (a *App) GetUpdateState() UpdateState {
	bundle, err := a.currentSettings()
	auto := a.pluginActive("ggdesk.updates") && err == nil && bundle.Settings[settingUpdateCheck] != "false"
	return UpdateState{Current: appVersion, Staged: a.stagedUpdate() != nil, AutoCheck: auto}
}

// CheckForUpdate 去 GitHub 看一眼有没有新版本。看过的时间记进配置，自动检查靠它决定今天还问不问。
func (a *App) CheckForUpdate() (UpdateInfo, error) {
	release, err := fetchLatestRelease(updateReleaseURL)
	if err != nil {
		return UpdateInfo{Current: appVersion}, err
	}
	now := time.Now()
	noteUpdateChecked(a, now)
	info := updateInfoFor(release, now)
	a.mu.Lock()
	a.updateRelease = release
	a.mu.Unlock()
	return info, nil
}

// noteUpdateChecked 把「刚检查过」的时间记进配置。包级变量是为了测试能换成不碰真实 config.ini 的实现
// （测试跑在仓库里，配置文件指的就是用户真正的那一份）。
var noteUpdateChecked = func(a *App, now time.Time) {
	a.saveSettingValue(settingUpdateChecked, strconv.FormatInt(now.Unix(), 10))
}

// autoUpdateDue 报告现在该不该做一次自动检查：开着自动检查，并且离上一次检查超过一天。
func autoUpdateDue(values map[string]string, now time.Time) bool {
	if values[settingUpdateCheck] == "false" {
		return false
	}
	last, err := strconv.ParseInt(strings.TrimSpace(values[settingUpdateChecked]), 10, 64)
	if err != nil {
		return true
	}
	return now.Sub(time.Unix(last, 0)) >= updateCheckInterval
}

// The manual updater stays available even when no background plugin is installed.
func (a *App) syncUpdateChecks(closing bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.updatesClosed = a.updatesClosed || closing
	if a.stopUpdates != nil {
		a.stopUpdates()
		a.stopUpdates = nil
	}
	if a.updatesClosed || a.ctx == nil || !a.extensionEnabled("ggdesk.updates") {
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.stopUpdates = cancel
	go a.updateCheckLoop(ctx)
}

func (a *App) updateCheckLoop(ctx context.Context) {
	timer := time.NewTimer(updateStarterDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		bundle, err := a.currentSettings()
		if err == nil && autoUpdateDue(bundle.Settings, time.Now()) {
			release, err := latestReleaseWithContext(ctx, updateReleaseURL)
			if err == nil && ctx.Err() == nil && a.extensionEnabled("ggdesk.updates") {
				now := time.Now()
				noteUpdateChecked(a, now)
				info := updateInfoFor(release, now)
				if info.HasUpdate {
					a.mu.Lock()
					a.updateRelease = release
					a.mu.Unlock()
					emitUpdateEvent(a.ctx, updateFoundEvent, info)
				}
			}
		}
		timer.Reset(time.Hour)
	}
}

// releaseForUpdate 拿到要装的那个 release：刚检查过、记得有更新的就用它，不然现查一次。
func (a *App) releaseForUpdate() (UpdateInfo, *githubRelease, error) {
	a.mu.Lock()
	cached := a.updateRelease
	a.mu.Unlock()
	if cached != nil {
		if info := updateInfoFor(cached, time.Now()); info.HasUpdate {
			return info, cached, nil
		}
	}
	release, err := fetchLatestRelease(updateReleaseURL)
	if err != nil {
		return UpdateInfo{Current: appVersion}, nil, err
	}
	info := updateInfoFor(release, time.Now())
	if !info.HasUpdate {
		return info, release, errors.New("现在已经是最新版本了")
	}
	a.mu.Lock()
	a.updateRelease = release
	a.mu.Unlock()
	return info, release, nil
}

// expectedChecksum 找出新版本的校验值：优先用附件里的 GGDeskGo.exe.sha256，没有就用接口给的 digest。
func (a *App) expectedChecksum(asset, checksumAsset *githubAsset) (string, error) {
	if checksumAsset != nil {
		text, err := a.fetchText(checksumAsset.BrowserDownloadURL)
		if err == nil {
			if sum := checksumFromText(text); sum != "" {
				return sum, nil
			}
		}
	}
	if sum := strings.TrimPrefix(asset.Digest, "sha256:"); len(sum) == sha256.Size*2 {
		if _, err := hex.DecodeString(sum); err == nil {
			return strings.ToLower(sum), nil
		}
	}
	return "", errUpdateNoChecksum
}

var checksumWords = regexp.MustCompile(`(?i)\b[0-9a-f]{64}\b`)

// checksumFromText 从 .sha256 文件的内容里取出校验值：<十六进制> 或 <十六进制>  文件名。
func checksumFromText(text string) string {
	return strings.ToLower(checksumWords.FindString(text))
}

func (a *App) fetchText(url string) (string, error) {
	response, err := updateHTTPClient.Get(url)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// DownloadUpdate 把新版本下载到程序旁边的 GGDeskGo.exe.new，边下边报进度；下完核对大小和校验值，
// 再看它是不是 Windows 可执行程序。哪一样不对就删掉，不装。
func (a *App) DownloadUpdate() (UpdateInfo, error) {
	info, release, err := a.releaseForUpdate()
	if err != nil {
		return info, err
	}
	asset := releaseAsset(release, updateAssetName)
	if asset == nil {
		return info, errUpdateNoAsset
	}
	expected, err := a.expectedChecksum(asset, releaseAsset(release, updateAssetName+updateChecksumSuffix))
	if err != nil {
		return info, err
	}
	dir := updateStagingDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return info, fmt.Errorf("程序所在的目录写不进去：%w", err)
	}
	staged := filepath.Join(dir, updateAssetName+updateStagedSuffix)
	sum, size, err := a.downloadToFile(asset.BrowserDownloadURL, staged, asset.Size)
	if err != nil {
		_ = os.Remove(staged)
		_ = os.Remove(staged + updatePartialSuffix)
		return info, err
	}
	a.emitUpdateProgress(UpdateProgress{Stage: "verify", Received: size, Total: size, Message: "下载完成，正在校验…"})
	if err := verifyStagedUpdate(staged, expected, sum, size); err != nil {
		_ = os.Remove(staged)
		return info, err
	}
	a.mu.Lock()
	a.staged = &stagedUpdate{path: staged, sum: sum, size: size}
	a.mu.Unlock()
	return info, nil
}

func (a *App) emitUpdateProgress(progress UpdateProgress) {
	emitUpdateEvent(a.ctx, updateProgressEvent, progress)
}

// downloadToFile 把 url 的内容下到 path，边下边算 SHA-256、每 150 毫秒报一次进度。
// 先写 .part，下完整了才改成正式的名字，半截文件不会被当成下载好的新版本。
func (a *App) downloadToFile(url, path string, size int64) (string, int64, error) {
	response, err := updateHTTPClient.Get(url)
	if err != nil {
		return "", 0, fmt.Errorf("下载没能开始：%w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("下载没能开始：GitHub 返回了 %s", response.Status)
	}
	if response.ContentLength > 0 {
		size = response.ContentLength
	}
	partial := path + updatePartialSuffix
	file, err := os.OpenFile(partial, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
	if err != nil {
		return "", 0, fmt.Errorf("程序所在的目录写不进去：%w", err)
	}
	hasher := sha256.New()
	buffer := make([]byte, 64<<10)
	received, reported := int64(0), time.Now()
	a.emitUpdateProgress(UpdateProgress{Stage: "download", Total: size, Message: "正在下载…"})
	for {
		read, readErr := response.Body.Read(buffer)
		if read > 0 {
			if _, err := file.Write(buffer[:read]); err != nil {
				file.Close()
				return "", 0, fmt.Errorf("写不进程序所在的目录：%w", err)
			}
			hasher.Write(buffer[:read])
			received += int64(read)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			file.Close()
			return "", 0, fmt.Errorf("下载中断了（%d / %d 字节）：%w", received, size, readErr)
		}
		if time.Since(reported) >= updateProgressStride {
			a.emitUpdateProgress(UpdateProgress{Stage: "download", Received: received, Total: size, Message: "正在下载…"})
			reported = time.Now()
		}
	}
	if err := file.Close(); err != nil {
		return "", 0, fmt.Errorf("写不进程序所在的目录：%w", err)
	}
	if size > 0 && received != size {
		return "", 0, fmt.Errorf("没有下完（%d / %d 字节），请重试", received, size)
	}
	if err := os.Rename(partial, path); err != nil {
		return "", 0, fmt.Errorf("程序所在的目录写不进去：%w", err)
	}
	return hex.EncodeToString(hasher.Sum(nil)), received, nil
}

// verifyStagedUpdate 核对一个下载好的文件：校验值、大小都得和发布页上的一样，还得是个 Windows 可执行程序。
func verifyStagedUpdate(path, expected, sum string, size int64) error {
	if sum == "" {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		hasher := sha256.New()
		_, err = io.Copy(hasher, file)
		file.Close()
		if err != nil {
			return fmt.Errorf("读不了下载好的文件：%w", err)
		}
		sum = hex.EncodeToString(hasher.Sum(nil))
	}
	if !strings.EqualFold(sum, expected) {
		return errUpdateChecksum
	}
	if info, err := os.Stat(path); err != nil || (size > 0 && info.Size() != size) {
		return errUpdateChecksum
	}
	if !looksLikeExecutable(path) {
		return errUpdateNotProgram
	}
	return nil
}

// looksLikeExecutable 报告一个文件是不是 Windows 可执行程序：以 MZ 开头，e_lfanew 指的位置上是 PE 签名。
// 下载到登录页、错误页之类的 HTML 时过不了这一关。
func looksLikeExecutable(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	var header [64]byte
	if _, err := io.ReadFull(file, header[:]); err != nil || header[0] != 'M' || header[1] != 'Z' {
		return false
	}
	offset := binary.LittleEndian.Uint32(header[60:64])
	if offset < 64 || offset > 1<<20 {
		return false
	}
	if _, err := file.Seek(int64(offset), io.SeekStart); err != nil {
		return false
	}
	var signature [4]byte
	if _, err := io.ReadFull(file, signature[:]); err != nil {
		return false
	}
	return signature[0] == 'P' && signature[1] == 'E' && signature[2] == 0 && signature[3] == 0
}

// InstallUpdate 用下载好的新版本换掉正在运行的程序，然后重新启动它。装的时候这个进程会自己退出。
// 装之前把下载好的文件再校验一遍：下载和安装之间它有可能被动过。
func (a *App) InstallUpdate() error {
	staged := a.stagedUpdate()
	if staged == nil {
		return errUpdateNotStaged
	}
	if err := verifyStagedUpdate(staged.path, staged.sum, "", staged.size); err != nil {
		_ = os.Remove(staged.path)
		a.clearStagedUpdate()
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("找不到自己的程序文件：%w", err)
	}
	// 留个记号：新版本启动时看到它，就知道自己是刚更新完的，顺便把旧文件清掉、告诉界面一声。
	_ = os.WriteFile(filepath.Join(filepath.Dir(self), updateInstalledMark), []byte(appVersion), 0644)
	a.emitUpdateProgress(UpdateProgress{Stage: "install", Message: "正在换上新版本，马上重新启动…"})
	if err := launchUpdateInstaller(staged.path, os.Getpid()); err != nil {
		_ = os.Remove(filepath.Join(filepath.Dir(self), updateInstalledMark))
		return err
	}
	a.clearStagedUpdate()
	a.quitFromTray()
	return nil
}

func (a *App) stagedUpdate() *stagedUpdate {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.staged
}

func (a *App) clearStagedUpdate() {
	a.mu.Lock()
	a.staged = nil
	a.mu.Unlock()
}

// OpenUpdatePage 在浏览器里打开发布页面。只认 github.com 下的地址：它来自网上的接口，不能随便拿来打开。
func (a *App) OpenUpdatePage(pageURL string) error {
	if !updatePageAllowed(pageURL) {
		return errors.New("发布页面的地址不对，没有打开")
	}
	return a.OpenURL(pageURL)
}

func updatePageAllowed(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Scheme != "https" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return (host == "github.com" || strings.HasSuffix(host, ".github.com")) && strings.HasPrefix(parsed.Path, "/LceAn/GGDesk/")
}

// relaunchAfterUpdate 换好文件之后正常启动新版本。包级变量是为了测试能换成不真的启动的实现。
var relaunchAfterUpdate = func(target string) error {
	command := exec.Command(target, updateCleanupFlag)
	command.Dir = filepath.Dir(target)
	if err := command.Start(); err != nil {
		return err
	}
	// 不等它：新版本自己会跑起来，安装器到此为止。
	go func() { _ = command.Wait() }()
	return nil
}

// runUpdateInstaller 是「安装器」要做的事：新版本的程序带着 --ggdesk-install <旧程序路径> <旧进程 pid> 跑起来时走这里，
// 返回值是退出码。0 是换好了、新版本也启动了；别的都是没换成，这时旧程序原样留着。
// 安装器跑起来的时候还没有日志，出错的经过写在旧程序旁边的 GGDeskGo.exe.install.log 里。
func runUpdateInstaller(target, pidText string) int {
	return runUpdateInstallerWithWait(target, pidText, updateInstallerWait)
}

func runUpdateInstallerWithWait(target, pidText string, wait time.Duration) int {
	logPath := target + ".install.log"
	finish := func(code int, message string) int {
		if message != "" {
			_ = os.WriteFile(logPath, []byte(time.Now().Format(time.DateTime)+" "+message+"\n"), 0644)
		}
		return code
	}
	pid, err := strconv.Atoi(strings.TrimSpace(pidText))
	if err != nil {
		return finish(2, "旧进程的 pid 不对："+pidText)
	}
	if !waitForProcessExit(pid, wait) {
		return finish(3, "旧进程一直没退出，没有换")
	}
	backup := target + updateBackupSuffix
	_ = os.Remove(backup)
	if err := os.Rename(target, backup); err != nil {
		return finish(4, "旧程序改不了名："+err.Error())
	}
	self, err := os.Executable()
	if err != nil || os.Rename(self, target) != nil {
		_ = os.Rename(backup, target) // 新程序放不上去，就把旧程序改回来
		return finish(5, "新程序改不了名")
	}
	if err := relaunchAfterUpdate(target); err != nil {
		_ = os.Rename(target, self)
		_ = os.Rename(backup, target)
		return finish(6, "新程序启动不了："+err.Error())
	}
	_ = os.Remove(logPath)
	return 0
}

// removeStaleUpdateFiles 在启动时清掉上次没装完的半成品：下了一半的 .part，以及放了一个小时以上的 .new / 安装器。
// 刚下好还没来得及装的（ GGDeskGo.exe.new 不到一小时）留着不管。
func removeStaleUpdateFiles() {
	stem := filepath.Join(updateStagingDir(), updateAssetName)
	for _, suffix := range []string{updateStagedSuffix + updatePartialSuffix, updateStagedSuffix, ".update.exe", ".install.log"} {
		path := stem + suffix
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		if strings.HasSuffix(suffix, updatePartialSuffix) || time.Since(info.ModTime()) > updateStaleAge {
			_ = os.Remove(path)
		}
	}
}

// removeReplacedExecutableLater 新版本带着 --ggdesk-cleanup 启动时调用：等一会儿，确认新版本真的跑起来了，
// 再清掉旧程序。新版本要是启动就崩，旧程序还在原地：手动把 GGDeskGo.exe.old 改回 GGDeskGo.exe 就回到更新之前。
func removeReplacedExecutableLater() {
	time.Sleep(updateCleanupDelay)
	self, err := os.Executable()
	if err != nil {
		return
	}
	_ = os.Remove(self + updateBackupSuffix)
}

// takeInstalledMark 读走「刚更新完」的记号（里面是更新之前的版本号），读完就删。
func takeInstalledMark() (string, bool) {
	self, err := os.Executable()
	if err != nil {
		return "", false
	}
	path := filepath.Join(filepath.Dir(self), updateInstalledMark)
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	_ = os.Remove(path)
	return strings.TrimSpace(string(data)), true
}
