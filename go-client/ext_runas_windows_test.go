package main

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestExtRunAsExtensionGuard(t *testing.T) {
	app := newShortcutFixture(t)
	insertShortcut(t, app, 1, "Virtual", "shell:AppsFolder", "uwp", 0)
	if err := app.LaunchShortcutAsUser(1); !errors.Is(err, errPluginInactive) {
		t.Fatalf("missing plugin store: %v", err)
	}
	app.plugins = &pluginStore{}
	app.plugins.active.Store(&map[string]bool{"ggdesk.audio": true})
	if err := app.LaunchShortcutAsUser(1); !errors.Is(err, errPluginInactive) {
		t.Fatalf("wrong extension enabled: %v", err)
	}
	app.plugins.active.Store(&map[string]bool{"ggdesk.runas": true})
	if err := app.LaunchShortcutAsUser(1); !errors.Is(err, errRunAsTarget) {
		t.Fatalf("guard did not reach target validation: %v", err)
	}
}

func TestExtRunAsSpec(t *testing.T) {
	const path = `C:\本地 应用\Example.EXE`
	const args = `--open "C:\文件 夹\a.txt" --name "" --label "A & B" --dir "C:\new folder\\"`
	info, err := runAsUserSpec(Shortcut{SourceType: "start_menu", ExePath: path, LnkPath: `C:\old.lnk`, Args: args})
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != uint32(unsafe.Sizeof(info)) || info.Mask != seeMaskNoAsync|seeMaskNoUI || info.Show != swShowNormal ||
		windows.UTF16PtrToString(info.Verb) != "runasuser" || windows.UTF16PtrToString(info.File) != path ||
		windows.UTF16PtrToString(info.Directory) != filepath.Dir(path) || windows.UTF16PtrToString(info.Parameters) != args {
		t.Fatalf("unexpected shell request: %+v", info)
	}
	info, err = runAsUserSpec(Shortcut{SourceType: "custom", ExePath: "D:/demo.exe"})
	if err != nil || info.Parameters != nil || windows.UTF16PtrToString(info.Directory) != `D:\` {
		t.Fatalf("no arguments: %+v %v", info, err)
	}
}

func TestExtRunAsRejectsUnsafeTargets(t *testing.T) {
	const exe = `C:\Apps\sample.exe`
	for _, source := range []string{"system", "desktop_shell", "url", "uwp", "folder", "unknown"} {
		if _, err := runAsUserSpec(Shortcut{SourceType: source, ExePath: exe}); err == nil {
			t.Errorf("accepted source %q", source)
		}
	}
	for _, target := range []string{
		"", "example.exe", `\app.exe`, "C:app.exe", "1:/app.exe", `C:\Example.exe /arg`, `"C:\Example.exe"`,
		`\\host\share\app.exe`, `//host/share/app.exe`, `\\?\C:\dir\app.exe`, `\\.\pipe\app.exe`,
		`C:\..\app.exe`, `C:\App\..\app.exe`, `C:\folder.\app.exe`, `C:\folder \app.exe`,
		`C:\Apps\example.txt:stream.exe`, `C:\app?.exe`, `C:\app.exe.`, `C:\folder\.exe`,
		`C:\AUX\demo.exe`, `C:\COM1\app.exe`, `C:\NUL\x.exe`,
		"C:\\bad\x00.exe", "C:\\bad\n.exe", "C:\\bad\u202e.exe",
		`shell:AppsFolder\Example.exe`, "ms-settings:display", "https://host/app.exe", "file:///C:/app.exe",
		`C:\x.cmd`, `C:\app.lnk`, `C:\x.ps1`, `C:\x.url`, `C:\x.bat`, `C:\x.com`, `C:\x.dll`,
		`C:\Cmd.exe`, `C:\Windows\EXPLORER.exe`, `C:\powershell.exe`, `C:\pwsh.exe`, `C:\rundll32.exe`,
		`C:\mshta.exe`, `C:\wscript.exe`, `C:\runas.exe`, `C:\shutdown.exe`,
	} {
		if _, err := runAsUserSpec(Shortcut{SourceType: "custom", ExePath: target, LnkPath: exe}); err == nil {
			t.Errorf("accepted target %q", target)
		}
	}
	for _, args := range []string{"a\x00b", "x\r\ny", `shell:AppsFolder\Example`, `"Shell:AppsFolder\example"`, `::{GUID}`} {
		if _, err := runAsUserSpec(Shortcut{ExePath: exe, Args: args}); err == nil {
			t.Errorf("accepted arguments %q", args)
		}
	}
	if _, err := runAsUserSpec(Shortcut{ExePath: exe, Args: strings.Repeat("\U00020000", 16384)}); err == nil {
		t.Error("accepted overlong UTF-16 arguments")
	}
}

func TestExtRunAsLocalFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "synthetic.exe")
	check := func(path string) error {
		t.Helper()
		info, err := runAsUserSpec(Shortcut{ExePath: path})
		if err != nil {
			t.Fatal(err)
		}
		return withRunAsProgram(info.File, func() error {
			t.Error("invalid file reached launch callback")
			return nil
		})
	}
	if err := check(path); !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		t.Fatalf("missing file: %v", err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := check(path); !errors.Is(err, errRunAsTarget) {
		t.Fatalf("directory: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("directory handle not released: %v", err)
	}
	if err := os.WriteFile(path, []byte("not a program"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := check(path); err == nil || !strings.Contains(err.Error(), "可执行程序") {
		t.Fatalf("renamed text: %v", err)
	}
	// 仅在临时卷提供 DOS 短名时检查别名；不修改系统的短名策略。
	longName, _ := windows.UTF16PtrFromString(path)
	shortName := make([]uint16, windows.MAX_PATH)
	n, err := windows.GetShortPathName(longName, &shortName[0], uint32(len(shortName)))
	if err == nil && n > 0 && int(n) < len(shortName) {
		if short := windows.UTF16ToString(shortName[:n]); !strings.EqualFold(short, path) {
			if err := check(short); !errors.Is(err, errRunAsTarget) {
				t.Fatalf("short alias: %v", err)
			}
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatalf("file handle not released: %v", err)
	}
}

func TestExtRunAsResult(t *testing.T) {
	for _, code := range []syscall.Errno{windows.ERROR_CANCELLED, windows.ERROR_REQUEST_ABORTED, windows.ERROR_OPERATION_ABORTED} {
		if err := runAsUserResult(0, 5, code); !errors.Is(err, errRunAsCancel) || !strings.HasPrefix(err.Error(), "已取消") {
			t.Errorf("cancel %d: %v", code, err)
		}
	}
	for _, code := range []syscall.Errno{0, windows.ERROR_ACCESS_DENIED, windows.ERROR_LOGON_FAILURE, windows.ERROR_NO_ASSOCIATION} {
		if err := runAsUserResult(0, 0, code); err == nil || errors.Is(err, errRunAsCancel) {
			t.Errorf("failure %d: %v", code, err)
		}
	}
	if err := runAsUserResult(0, 5, syscall.Errno(0)); !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Errorf("missing last error: %v", err)
	}
	if err := runAsUserResult(1, 0, windows.ERROR_CANCELLED); err != nil {
		t.Errorf("stale last error on success: %v", err)
	}
}

func TestExtRunAsCountsOnlyAcceptedLaunches(t *testing.T) {
	app := newShortcutFixture(t)
	app.readSettings = func() (SettingsBundle, error) {
		t.Fatal("must not read focus-running settings")
		return SettingsBundle{}, nil
	}
	insertShortcut(t, app, 1, "Example", `C:\Apps\sample.exe`, "custom", 0)
	var calls int
	var result error
	launch := func(s Shortcut) error {
		calls++
		if s.ID != 1 || s.ExePath != `C:\Apps\sample.exe` {
			t.Fatalf("unexpected shortcut: %+v", s)
		}
		return result
	}
	for _, result = range []error{errRunAsCancel, windows.ERROR_ACCESS_DENIED, nil} {
		if err := app.launchAsUser(1, launch); !errors.Is(err, result) {
			t.Fatalf("launch: %v, want %v", err, result)
		}
		s, err := app.getShortcut(1)
		if err != nil || (result != nil && (s.RunCount != 0 || s.LastRunAt != "")) ||
			(result == nil && (s.RunCount != 1 || s.LastRunAt == "")) {
			t.Fatalf("incorrect launch count: %+v err=%v", s, err)
		}
	}
	if _, err := app.db.Exec("UPDATE shortcuts SET deleted_at='deleted' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if err := app.launchAsUser(1, launch); !errors.Is(err, sql.ErrNoRows) || calls != 3 {
		t.Fatalf("deleted item: calls=%d err=%v", calls, err)
	}
}
