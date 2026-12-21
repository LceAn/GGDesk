//go:build !windows

package main

import "os"

// terminateProcessNow 其它平台按常规方式退出。
func terminateProcessNow() {
	os.Exit(0)
}
