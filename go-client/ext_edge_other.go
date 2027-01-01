//go:build !windows

package main

import (
	"context"
	"errors"
)

func startNativeEdgeBar(context.Context, *edgeBarRun) (func(), error) {
	return nil, errors.New("屏幕边缘启动栏仅支持 Windows")
}
