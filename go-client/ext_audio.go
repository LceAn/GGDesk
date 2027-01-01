package main

import "sync"

type AudioState struct {
	Volume int  `json:"volume"`
	Muted  bool `json:"muted"`
}

type audioEndpoint interface {
	volume() (int, error)
	muted() (bool, error)
	setVolume(int) error
	setMuted(bool) error
}

type audioChange func(audioEndpoint) error

var (
	audioControlMu sync.Mutex
	visitAudio     = visitDefaultAudioEndpoint
)

// 页面与搜索快捷动作共用一把锁。相对调整、静音切换和回读必须在同一个端点上完成。
func (a *App) controlAudio(change audioChange) (AudioState, error) {
	audioControlMu.Lock()
	defer audioControlMu.Unlock()
	if err := a.requireExtension("ggdesk.audio"); err != nil {
		return AudioState{}, err
	}
	var state AudioState
	err := visitAudio(func(device audioEndpoint) error {
		if change != nil {
			if err := change(device); err != nil {
				return err
			}
		}
		volume, err := device.volume()
		if err != nil {
			return err
		}
		muted, err := device.muted()
		if err != nil {
			return err
		}
		state = AudioState{Volume: volume, Muted: muted}
		return nil
	})
	return state, err
}

func (a *App) GetAudioState() (AudioState, error) {
	return a.controlAudio(nil)
}

func (a *App) SetAudioVolume(percent int) (AudioState, error) {
	return a.controlAudio(audioVolumeChange(percent, false))
}

func (a *App) AdjustAudioVolume(delta int) (AudioState, error) {
	return a.controlAudio(audioVolumeChange(delta, true))
}

func audioVolumeChange(value int, relative bool) audioChange {
	return func(device audioEndpoint) error {
		percent := value
		if relative {
			current, err := device.volume()
			if err != nil {
				return err
			}
			percent = current + max(-100, min(100, value))
		}
		return device.setVolume(max(0, min(100, percent)))
	}
}

func (a *App) SetAudioMuted(muted bool) (AudioState, error) {
	return a.controlAudio(func(device audioEndpoint) error {
		return device.setMuted(muted)
	})
}

func (a *App) ToggleAudioMute() (AudioState, error) {
	return a.controlAudio(toggleAudioMute)
}

func toggleAudioMute(device audioEndpoint) error {
	muted, err := device.muted()
	if err != nil {
		return err
	}
	return device.setMuted(!muted)
}
