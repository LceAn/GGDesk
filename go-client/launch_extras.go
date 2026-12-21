package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// launchTarget 是普通启动的落点（Windows 上是 ShellExecuteEx）。包级变量是为了测试能换成记录器：
// 启动类测试不该真的把程序开起来。
var launchTarget = launchNormal

// categoryLaunchGap 是「启动整个分类」时两个程序之间的间隔：连着几十个 ShellExecute 同时起，
// 磁盘和 CPU 会一起抢，反而更慢；错开一点，先启动的先出窗口。
const categoryLaunchGap = 150 * time.Millisecond

// CategoryLaunchReport 是「启动整个分类」的结果。
type CategoryLaunchReport struct {
	Launched int      `json:"launched"`
	Skipped  int      `json:"skipped"` // 需要先确认的系统命令（关机、清空回收站）不跟着一起执行
	Failed   []string `json:"failed"`  // 启动失败的条目：「名称：原因」
}

// LaunchCategory 按手动排序的顺序启动一个分类里的全部条目（一键打开一组工作用的程序）。
// 会丢数据的系统命令（关机、重启、注销、清空回收站）跳过：它们不该因为放在某个分类里就被一起执行。
// 一条失败不影响其余的，失败的名字和原因一起返回。
func (a *App) LaunchCategory(category string) (CategoryLaunchReport, error) {
	if err := a.ensureDB(); err != nil {
		return CategoryLaunchReport{}, err
	}
	category = cleanCategory(category)
	rows, err := a.ListShortcuts(ShortcutFilter{Category: category, SortBy: "custom"})
	if err != nil {
		return CategoryLaunchReport{}, err
	}
	report := CategoryLaunchReport{Failed: []string{}}
	for i, s := range rows {
		if i > 0 {
			time.Sleep(categoryLaunchGap)
		}
		if s.SourceType == "system" {
			if cmd, ok := lookupSystemCommand(s.ExePath); ok && cmd.Confirm {
				report.Skipped++
				continue
			}
		}
		if err := a.LaunchShortcut(s.ID); err != nil {
			report.Failed = append(report.Failed, fmt.Sprintf("%s：%v", s.Name, err))
			continue
		}
		report.Launched++
	}
	return report, nil
}

// OpenURL 用默认浏览器打开一个 http / https 网址（搜索框里的「打开网址」和「联网搜索」走这里）。
// 只认网页地址：别的协议（file:、ms-settings:、javascript:）不经这里打开，免得搜索框变成随手执行协议的入口。
func (a *App) OpenURL(url string) error {
	url = strings.TrimSpace(url)
	if !looksLikeURL(url) {
		return errors.New("只能打开 http / https 网址")
	}
	return launchTarget(url, "")
}
