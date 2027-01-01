//go:build !windows

package main

import "errors"

func visitDefaultAudioEndpoint(func(audioEndpoint) error) error {
	return errors.New("音量控制仅支持 Windows")
}
