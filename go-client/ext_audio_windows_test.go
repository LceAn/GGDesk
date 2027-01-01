package main

import (
	"errors"
	"math"
	"strings"
	"sync"
	"syscall"
	"testing"
	"unsafe"
)

// 只向 SyscallN 提供测试回调，绝不初始化 COM 或连接真实设备。
func TestExtAudioMockEndpoint(t *testing.T) {
	type object struct {
		table *[16]uintptr
		name  string
	}
	enum := &object{new([16]uintptr), "enum"}
	device := &object{new([16]uintptr), "device"}
	volume := &object{new([16]uintptr), "volume"}
	var released, fail string
	var scalar float32 = 0.375
	var mute int32 = -1
	var visits, writes int
	const failed = 0x80004005
	release := syscall.NewCallback(func(o *object) uintptr {
		released += o.name + " "
		return 0
	})
	for _, o := range []*object{enum, device, volume} {
		o.table[2] = release
	}
	create := syscall.NewCallback(func(class unsafe.Pointer, outer, ctx uintptr, iid unsafe.Pointer, out *unsafe.Pointer) uintptr {
		visits++
		if class != unsafe.Pointer(audioEnumeratorClass) || outer != 0 || ctx != 1 || iid != unsafe.Pointer(audioEnumeratorIID) {
			return failed
		}
		if fail == "create" {
			return failed
		}
		*out = unsafe.Pointer(enum)
		return 0
	})
	enum.table[4] = syscall.NewCallback(func(o *object, flow, role uintptr, out *unsafe.Pointer) uintptr {
		if o != enum || flow != 0 || role != 0 || fail == "default" {
			return 0x80070490
		}
		*out = unsafe.Pointer(device)
		return 0
	})
	device.table[3] = syscall.NewCallback(func(o *object, iid unsafe.Pointer, ctx, params uintptr, out *unsafe.Pointer) uintptr {
		if o != device || iid != unsafe.Pointer(audioVolumeIID) || ctx != 1 || params != 0 || fail == "activate" {
			return failed
		}
		*out = unsafe.Pointer(volume)
		return 0
	})
	volume.table[7] = syscall.NewCallback(func(o *object, bits, event uintptr) uintptr {
		if o != volume || event != 0 || fail == "set" {
			return failed
		}
		writes++
		scalar = math.Float32frombits(uint32(bits))
		return 0
	})
	volume.table[9] = syscall.NewCallback(func(o *object, out *float32) uintptr {
		if o != volume || fail == "volume" {
			return failed
		}
		*out = scalar
		return 0
	})
	volume.table[14] = syscall.NewCallback(func(o *object, value, event uintptr) uintptr {
		if o != volume || value > 1 || event != 0 || fail == "mute" {
			return failed
		}
		writes++
		mute = int32(value)
		return 1 // S_FALSE 也是成功。
	})
	volume.table[15] = syscall.NewCallback(func(o *object, out *int32) uintptr {
		if o != volume || fail == "muted" {
			return failed
		}
		*out = mute
		return 0
	})

	original := visitAudio
	visitAudio = func(fn func(audioEndpoint) error) error {
		return visitAudioInCOM(create, fn)
	}
	t.Cleanup(func() { visitAudio = original })
	app := &App{plugins: &pluginStore{}}
	app.plugins.active.Store(&map[string]bool{"ggdesk.runas": true})
	result := func(_ AudioState, err error) error { return err }
	for _, err := range []error{
		result(app.GetAudioState()), result(app.SetAudioVolume(20)), result(app.AdjustAudioVolume(5)),
		result(app.SetAudioMuted(true)), result(app.SetAudioMuted(false)), result(app.ToggleAudioMute()),
	} {
		if !errors.Is(err, errPluginInactive) || visits != 0 {
			t.Fatalf("disabled: visits=%d err=%v", visits, err)
		}
	}
	app.plugins.active.Store(&map[string]bool{"ggdesk.audio": true})
	const all = "volume device enum "
	for _, tc := range []struct {
		name string
		call func() (AudioState, error)
		want AudioState
	}{
		{"read", app.GetAudioState, AudioState{38, true}},
		{"absolute", func() (AudioState, error) { return app.SetAudioVolume(52) }, AudioState{52, true}},
		{"down", func() (AudioState, error) { return app.AdjustAudioVolume(-5) }, AudioState{47, true}},
		{"up", func() (AudioState, error) { return app.AdjustAudioVolume(5) }, AudioState{52, true}},
		{"unmute", func() (AudioState, error) { return app.SetAudioMuted(false) }, AudioState{52, false}},
		{"mute", func() (AudioState, error) { return app.SetAudioMuted(true) }, AudioState{52, true}},
		{"toggle off", app.ToggleAudioMute, AudioState{52, false}},
		{"toggle on", app.ToggleAudioMute, AudioState{52, true}},
		{"overflow", func() (AudioState, error) { return app.AdjustAudioVolume(math.MaxInt) }, AudioState{100, true}},
		{"underflow", func() (AudioState, error) { return app.AdjustAudioVolume(math.MinInt) }, AudioState{0, true}},
		{"upper", func() (AudioState, error) { return app.SetAudioVolume(101) }, AudioState{100, true}},
		{"lower", func() (AudioState, error) { return app.SetAudioVolume(-1) }, AudioState{0, true}},
	} {
		released = ""
		got, err := tc.call()
		if err != nil || got != tc.want || released != all {
			t.Fatalf("%s: got %+v, %v, release=%q", tc.name, got, err, released)
		}
	}
	for _, tc := range []struct {
		failure string
		change  audioChange
		release string
	}{
		{"create", nil, ""},
		{"default", nil, "enum "},
		{"activate", nil, "device enum "},
		{"volume", audioVolumeChange(5, true), all},
		{"muted", toggleAudioMute, all},
		{"set", audioVolumeChange(72, false), all},
		{"mute", toggleAudioMute, all},
		{"nan", nil, all},
	} {
		fail, released = tc.failure, ""
		if fail == "nan" {
			scalar = float32(math.NaN())
		}
		before := writes
		got, err := app.controlAudio(tc.change)
		if err == nil || got != (AudioState{}) || released != tc.release || writes != before {
			t.Fatalf("%s: got %+v, %v, release=%q writes=%d", fail, got, err, released, writes-before)
		}
		if fail == "default" && !strings.Contains(err.Error(), "默认播放设备") {
			t.Errorf("unexpected error: %v", err)
		}
	}

	fail, scalar = "", 0
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			if _, err := app.AdjustAudioVolume(1); err != nil {
				t.Errorf("adjust: %v", err)
			}
		})
	}
	wg.Wait()
	if scalar != 0.4 {
		t.Fatalf("lost concurrent adjustment: %v", scalar)
	}
}
