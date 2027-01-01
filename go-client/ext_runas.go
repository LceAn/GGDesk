package main

import (
	"errors"
	"sync"
)

var runAsUserDialog sync.Mutex

func (a *App) LaunchShortcutAsUser(id int64) error {
	if err := a.requireExtension("ggdesk.runas"); err != nil {
		return err
	}
	if id <= 0 {
		return errors.New("无效的快捷方式")
	}
	if !runAsUserDialog.TryLock() {
		return errors.New("已有其他用户启动请求正在处理")
	}
	defer runAsUserDialog.Unlock()
	if err := a.ensureDB(); err != nil {
		return err
	}
	return a.launchAsUser(id, launchLocalAsUser)
}

// 不经过 LaunchShortcut：当前会话的已有窗口不能代替另一个用户的启动请求。
func (a *App) launchAsUser(id int64, launch func(Shortcut) error) error {
	s, err := a.getShortcut(id)
	if err != nil {
		return err
	}
	program, err := resolveProgram(s)
	if err != nil {
		return err
	}
	if err := launch(program); err != nil {
		return err
	}
	a.markLaunched(id)
	return nil
}
