package main

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

var (
	audioEnumeratorClass = ole.NewGUID("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	audioEnumeratorIID   = ole.NewGUID("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	audioVolumeIID       = ole.NewGUID("{5CDF2C82-841E-4546-9722-0CF74078229A}")
)

// mmdeviceapi.h / endpointvolume.h，槽位含 IUnknown 的三个方法。
const (
	audioGetDefaultEndpoint = 4
	audioActivate           = 3
	audioSetMasterScalar    = 7
	audioGetMasterScalar    = 9
	audioSetMute            = 14
	audioGetMute            = 15
)

type coreAudioEndpoint struct{ ptr unsafe.Pointer }

// COM 回调可能使 Go 栈迁移；传给原生方法的输出地址必须在调用期间保持稳定。
//
//go:uintptrescapes
func audioCall(method uintptr, args ...uintptr) uintptr {
	hr, _, _ := syscall.SyscallN(method, args...)
	return hr
}

func audioResult(action string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("%s失败 (0x%08X)", action, uint32(hr))
	}
	return nil
}

func visitDefaultAudioEndpoint(fn func(audioEndpoint) error) error {
	err := errors.New("初始化 Windows 音频服务失败")
	withComShell(func() {
		err = visitAudioInCOM(procCoCreateInstance.Addr(), fn)
	})
	return err
}

// 每次重新查询 eRender / eConsole，默认输出切换后不再持有旧设备。
func visitAudioInCOM(create uintptr, fn func(audioEndpoint) error) error {
	var enumerator, device, volume unsafe.Pointer
	hr := audioCall(create, uintptr(unsafe.Pointer(audioEnumeratorClass)), 0,
		windows.CLSCTX_INPROC_SERVER, uintptr(unsafe.Pointer(audioEnumeratorIID)), uintptr(unsafe.Pointer(&enumerator)))
	if err := audioResult("连接 Windows 音频服务", hr); err != nil {
		return err
	}
	if enumerator == nil {
		return errors.New("音频设备枚举器不可用")
	}
	defer iunknownRelease(enumerator)

	hr = audioCall(iunknownVtable(enumerator, audioGetDefaultEndpoint),
		uintptr(enumerator), 0, 0, uintptr(unsafe.Pointer(&device)))
	if uint32(hr) == 0x80070490 || (int32(hr) >= 0 && device == nil) {
		return errors.New("未找到默认播放设备")
	}
	if err := audioResult("获取默认播放设备", hr); err != nil {
		return err
	}
	defer iunknownRelease(device)

	hr = audioCall(iunknownVtable(device, audioActivate), uintptr(device),
		uintptr(unsafe.Pointer(audioVolumeIID)), windows.CLSCTX_INPROC_SERVER, 0, uintptr(unsafe.Pointer(&volume)))
	if err := audioResult("激活音量控制", hr); err != nil {
		return err
	}
	if volume == nil {
		return errors.New("播放设备不支持音量控制")
	}
	defer iunknownRelease(volume)
	return fn(coreAudioEndpoint{volume})
}

func (d coreAudioEndpoint) volume() (int, error) {
	var scalar float32
	hr := audioCall(iunknownVtable(d.ptr, audioGetMasterScalar), uintptr(d.ptr), uintptr(unsafe.Pointer(&scalar)))
	if err := audioResult("读取音量", hr); err != nil {
		return 0, err
	}
	if !(scalar >= 0 && scalar <= 1) {
		return 0, errors.New("播放设备返回了无效音量")
	}
	return int(math.Round(float64(scalar * 100))), nil
}

func (d coreAudioEndpoint) muted() (bool, error) {
	var muted int32
	hr := audioCall(iunknownVtable(d.ptr, audioGetMute), uintptr(d.ptr), uintptr(unsafe.Pointer(&muted)))
	return muted != 0, audioResult("读取静音状态", hr)
}

func (d coreAudioEndpoint) setVolume(percent int) error {
	// Windows/amd64 的 SyscallN 把前四个参数同时传到 XMM；ARM 的浮点 ABI 不同。
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "386" {
		return errors.New("此架构暂不支持设置音量")
	}
	bits := math.Float32bits(float32(percent) / 100)
	hr := audioCall(iunknownVtable(d.ptr, audioSetMasterScalar), uintptr(d.ptr), uintptr(bits), 0)
	return audioResult("设置音量", hr)
}

func (d coreAudioEndpoint) setMuted(muted bool) error {
	var value uintptr
	if muted {
		value = 1
	}
	hr := audioCall(iunknownVtable(d.ptr, audioSetMute), uintptr(d.ptr), value, 0)
	return audioResult("设置静音状态", hr)
}
