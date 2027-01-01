//go:build !windows

package main

import "errors"

func launchLocalAsUser(Shortcut) error {
	return errors.New("以其他用户身份运行仅支持 Windows")
}
