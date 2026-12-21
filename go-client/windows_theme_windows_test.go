//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// themeRegistryStub 把读、写、广播换成假的：测试里不真的去翻用户当前的深浅色。
type themeRegistryStub struct {
	values     map[string]uint32
	writes     []string
	broadcasts int
	readErr    error
	writeErr   error
}

func stubThemeRegistry(t *testing.T, apps, system uint32) *themeRegistryStub {
	t.Helper()
	stub := &themeRegistryStub{values: map[string]uint32{themeAppsValue: apps, themeSystemValue: system}}
	originalRead, originalWrite, originalBroadcast := readThemeValue, writeThemeValue, broadcastTheme
	readThemeValue = func(name string) (uint32, error) {
		if stub.readErr != nil {
			return 0, stub.readErr
		}
		return stub.values[name], nil
	}
	writeThemeValue = func(name string, value uint32) error {
		if stub.writeErr != nil {
			return stub.writeErr
		}
		stub.writes = append(stub.writes, fmt.Sprintf("%s=%d", name, value))
		stub.values[name] = value
		return nil
	}
	broadcastTheme = func() { stub.broadcasts++ }
	t.Cleanup(func() {
		readThemeValue, writeThemeValue, broadcastTheme = originalRead, originalWrite, originalBroadcast
	})
	return stub
}

func (stub *themeRegistryStub) expect(t *testing.T, label string, wantWrites string, wantBroadcasts int, wantApps, wantSystem uint32) {
	t.Helper()
	if got := strings.Join(stub.writes, ","); got != wantWrites {
		t.Fatalf("%s：writes = %q, want %q", label, got, wantWrites)
	}
	if stub.broadcasts != wantBroadcasts {
		t.Fatalf("%s：broadcasts = %d, want %d", label, stub.broadcasts, wantBroadcasts)
	}
	if stub.values[themeAppsValue] != wantApps || stub.values[themeSystemValue] != wantSystem {
		t.Fatalf("%s：apps = %d, system = %d, want %d / %d", label, stub.values[themeAppsValue], stub.values[themeSystemValue], wantApps, wantSystem)
	}
}

// reset 清掉这一轮的写入和广播记录，下一轮重新数。
func (stub *themeRegistryStub) reset() {
	stub.writes = nil
	stub.broadcasts = 0
}

const (
	themeLight = uint32(1)
	themeDark  = uint32(0)
)

// 「切换深浅色」：两边都暗才换浅色；其余情况（包括一深一浅的中间状态）换到深色。已经是目标时什么也不写、不广播。
func TestSwitchWindowsThemeToggle(t *testing.T) {
	stub := stubThemeRegistry(t, themeLight, themeLight)
	if err := switchWindowsTheme("theme-toggle"); err != nil {
		t.Fatal(err)
	}
	stub.expect(t, "浅 → 深", "AppsUseLightTheme=0,SystemUsesLightTheme=0", 1, themeDark, themeDark)

	stub.reset()
	if err := switchWindowsTheme("theme-toggle"); err != nil {
		t.Fatal(err)
	}
	stub.expect(t, "深 → 浅", "AppsUseLightTheme=1,SystemUsesLightTheme=1", 1, themeLight, themeLight)

	// 中间状态：应用深、系统浅 → 换到深色，只写系统那一个值。
	stub.values[themeAppsValue] = themeDark
	stub.reset()
	if err := switchWindowsTheme("theme-toggle"); err != nil {
		t.Fatal(err)
	}
	stub.expect(t, "半深 → 深", "SystemUsesLightTheme=0", 1, themeDark, themeDark)

	stub.reset()
	if err := switchWindowsTheme("theme-toggle"); err != nil {
		t.Fatal(err)
	}
	stub.expect(t, "已经全深 → 浅", "AppsUseLightTheme=1,SystemUsesLightTheme=1", 1, themeLight, themeLight)
}

// 「深色模式」「浅色模式」换到指定的那一边；已经是对的就什么也不做。
func TestSwitchWindowsThemeExplicitModes(t *testing.T) {
	stub := stubThemeRegistry(t, themeLight, themeDark)
	if err := switchWindowsTheme("theme-dark"); err != nil {
		t.Fatal(err)
	}
	stub.expect(t, "→ 深色", "AppsUseLightTheme=0", 1, themeDark, themeDark)

	stub.reset()
	if err := switchWindowsTheme("theme-dark"); err != nil {
		t.Fatal(err)
	}
	stub.expect(t, "已经是深色", "", 0, themeDark, themeDark)

	if err := switchWindowsTheme("theme-light"); err != nil {
		t.Fatal(err)
	}
	stub.expect(t, "→ 浅色", "AppsUseLightTheme=1,SystemUsesLightTheme=1", 1, themeLight, themeLight)

	// 不认识的动作按深色处理（库里的动作名写错了也不会把人切到相反的那一边）。
	stub.reset()
	if err := switchWindowsTheme("theme-something"); err != nil {
		t.Fatal(err)
	}
	stub.expect(t, "未知动作 → 深色", "AppsUseLightTheme=0,SystemUsesLightTheme=0", 1, themeDark, themeDark)
}

// 读不到、写不进去：带着原因报错，写成功一半时不广播。
func TestSwitchWindowsThemeReportsRegistryErrors(t *testing.T) {
	stub := stubThemeRegistry(t, themeLight, themeLight)
	stub.readErr = errors.New("拒绝访问")
	if err := switchWindowsTheme("theme-toggle"); err == nil || !strings.Contains(err.Error(), "读取") || !strings.Contains(err.Error(), "拒绝访问") {
		t.Fatalf("读失败 = %v", err)
	}
	stub.readErr = nil
	stub.writeErr = errors.New("磁盘满")
	if err := switchWindowsTheme("theme-toggle"); err == nil || !strings.Contains(err.Error(), "写入") || !strings.Contains(err.Error(), "磁盘满") {
		t.Fatalf("写失败 = %v", err)
	}
	if stub.broadcasts != 0 {
		t.Fatalf("没写成功就广播了 %d 次", stub.broadcasts)
	}
}

// 三条深浅色命令在库里，走的是这个动作，图标是自己画的图形；经 runSystemCommand 也到得了。
func TestThemeCommandsRunThroughTheRunner(t *testing.T) {
	for id, action := range map[string]string{"theme-toggle": "theme-toggle", "theme-dark": "theme-dark", "theme-light": "theme-light"} {
		cmd, ok := lookupSystemCommand("sys:" + id)
		if !ok || cmd.Action != action || cmd.Confirm || cmd.Target != "" {
			t.Fatalf("sys:%s = %+v, %v", id, cmd, ok)
		}
		if cmd.Icon.kind != "glyph" || !hasCommandGlyph(cmd.Icon.location) {
			t.Fatalf("%s 的图标 %s:%s 不是认得的图形", id, cmd.Icon.kind, cmd.Icon.location)
		}
	}
	stub := stubThemeRegistry(t, themeLight, themeLight)
	if err := runSystemCommand(SystemCommand{ID: "x", Action: "theme-toggle"}); err != nil {
		t.Fatal(err)
	}
	stub.expect(t, "runSystemCommand", "AppsUseLightTheme=0,SystemUsesLightTheme=0", 1, themeDark, themeDark)
}

// 真的读写注册表：指到自己建的一个临时键上（HKCU\Software\GGDeskThemeTest-<进程号>，测完删掉），
// 不碰用户真实的深浅色设置。键和值不存在时按浅色算。
func TestPersonalizeValueRoundTripInRegistry(t *testing.T) {
	original := personalizeKeyPath
	testPath := fmt.Sprintf(`Software\GGDeskThemeTest-%d`, os.Getpid())
	personalizeKeyPath = testPath
	// 先删临时键，再还原路径——顺序反了会去删用户真实的那个键。
	t.Cleanup(func() {
		registry.DeleteKey(registry.CURRENT_USER, testPath)
		personalizeKeyPath = original
	})
	registry.DeleteKey(registry.CURRENT_USER, testPath)

	if got, err := readPersonalizeValue(themeAppsValue); err != nil || got != themeLight {
		t.Fatalf("还没有这个键时 = %d, %v, want 浅色", got, err)
	}
	if err := writePersonalizeValue(themeAppsValue, themeDark); err != nil {
		t.Fatalf("写入（键还不存在，要建出来）：%v", err)
	}
	if got, err := readPersonalizeValue(themeAppsValue); err != nil || got != themeDark {
		t.Fatalf("写入后读到 %d, %v, want 深色", got, err)
	}
	if got, err := readPersonalizeValue(themeSystemValue); err != nil || got != themeLight {
		t.Fatalf("没有的值 = %d, %v, want 浅色", got, err)
	}
	// 存进去的是 REG_DWORD，和系统自己写的一致。
	key, err := registry.OpenKey(registry.CURRENT_USER, personalizeKeyPath, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	value, kind, err := key.GetIntegerValue(themeAppsValue)
	key.Close()
	if err != nil || kind != registry.DWORD || value != 0 {
		t.Fatalf("值 = %d, 类型 %d, %v, want 0 / DWORD(%d)", value, kind, err, registry.DWORD)
	}
	if err := writePersonalizeValue(themeAppsValue, themeLight); err != nil {
		t.Fatal(err)
	}
	if got, err := readPersonalizeValue(themeAppsValue); err != nil || got != themeLight {
		t.Fatalf("改回浅色后读到 %d, %v", got, err)
	}
	// 整套流程（读 → 写 → 换回来）在真实的注册表函数上也通。
	originalRead, originalWrite, originalBroadcast := readThemeValue, writeThemeValue, broadcastTheme
	readThemeValue, writeThemeValue = readPersonalizeValue, writePersonalizeValue
	broadcastTheme = func() {}
	t.Cleanup(func() {
		readThemeValue, writeThemeValue, broadcastTheme = originalRead, originalWrite, originalBroadcast
	})
	if err := switchWindowsTheme("theme-dark"); err != nil {
		t.Fatalf("switchWindowsTheme: %v", err)
	}
	if got, err := readPersonalizeValue(themeSystemValue); err != nil || got != themeDark {
		t.Fatalf("系统值 = %d, %v, want 深色", got, err)
	}
	if err := switchWindowsTheme("theme-light"); err != nil {
		t.Fatal(err)
	}
	if got, _ := readPersonalizeValue(themeAppsValue); got != themeLight {
		t.Fatalf("最后 = %d, want 浅色", got)
	}
}

// 只读地看一眼用户真实的设置：能读出 0 / 1 之一，不报错（不写）。
func TestReadRealPersonalizeValuesReadOnly(t *testing.T) {
	for _, name := range []string{themeAppsValue, themeSystemValue} {
		value, err := readPersonalizeValue(name)
		if err != nil || value > 1 {
			t.Fatalf("%s = %d, %v, want 0 或 1", name, value, err)
		}
	}
}
