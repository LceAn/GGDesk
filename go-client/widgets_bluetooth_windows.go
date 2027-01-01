//go:build windows

package main

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 复用桌面刷新周期。预览与桌面共享同一份不可变快照，关闭时停止读取。
const bluetoothInterval = 15 * time.Second

func (s *desktopFenceService) currentBluetooth() *BluetoothSnapshot {
	s.bluetoothMu.Lock()
	defer s.bluetoothMu.Unlock()
	s.mu.Lock()
	if !s.widgets.Bluetooth || s.closed || s.readBluetooth == nil {
		s.mu.Unlock()
		return nil
	}
	now := s.now()
	previous := s.bluetooth
	if previous != nil && now.Sub(s.bluetoothAt) < bluetoothInterval && !now.Before(s.bluetoothAt) {
		s.mu.Unlock()
		return previous
	}
	s.mu.Unlock()

	devices, err := s.readBluetooth()
	next := &BluetoothSnapshot{Devices: devices, Unavailable: err != nil}
	s.mu.Lock()
	if !s.widgets.Bluetooth || s.closed {
		s.mu.Unlock()
		return nil
	}
	s.bluetooth, s.bluetoothAt = next, now
	s.mu.Unlock()
	if s.onBluetooth != nil && (previous == nil || next.Unavailable != previous.Unavailable || !slices.Equal(previous.Devices, devices)) {
		s.onBluetooth(*next)
	}
	return next
}

// Windows 将耳机的电量和设备名分别放在免提服务和主节点上，按设备容器归并。
type bluetoothNode struct {
	id, name        string
	root, connected bool
	battery         int
}

type bluetoothContainer struct {
	categories       string
	known, connected bool
}

func connectedBluetooth(nodes []bluetoothNode, lookup func(string) bluetoothContainer) []BluetoothDevice {
	batteries := map[string]int{}
	for _, n := range nodes {
		if n.battery >= 0 && n.battery <= 100 {
			if _, found := batteries[n.id]; !found || n.root {
				batteries[n.id] = n.battery
			}
		}
	}
	devices := []BluetoothDevice{}
	seen := map[string]bool{}
	for _, n := range nodes {
		if !n.root || seen[n.id] {
			continue
		}
		container := lookup(n.id)
		if !container.connected && (container.known || !n.connected) {
			continue
		}
		seen[n.id] = true
		level, ok := batteries[n.id]
		if !ok {
			level = -1
		}
		name := strings.TrimSpace(n.name)
		if name == "" {
			name = "蓝牙设备"
		}
		devices = append(devices, BluetoothDevice{Name: name, Kind: bluetoothKind(container.categories, name), Battery: level})
	}
	// 低电量优先，未上报的排在最后。枚举顺序变化不触发重画。
	slices.SortFunc(devices, func(a, b BluetoothDevice) int {
		if a.Battery < 0 && b.Battery >= 0 {
			return 1
		}
		if b.Battery < 0 && a.Battery >= 0 {
			return -1
		}
		if d := cmp.Compare(a.Battery, b.Battery); d != 0 {
			return d
		}
		if d := strings.Compare(a.Name, b.Name); d != 0 {
			return d
		}
		return strings.Compare(a.Kind, b.Kind)
	})
	return devices
}

func bluetoothKind(categories, name string) string {
	for _, text := range []string{strings.ToLower(categories), strings.ToLower(name)} {
		switch {
		case strings.Contains(text, "mouse"), strings.Contains(text, "鼠标"):
			return "mouse"
		case strings.Contains(text, "keyboard"), strings.Contains(text, "键盘"):
			return "keyboard"
		case strings.Contains(text, "speaker"), strings.Contains(text, "音箱"), strings.Contains(text, "音响"):
			return "speaker"
		case strings.Contains(text, "headphone"), strings.Contains(text, "headset"), strings.Contains(text, "buds"), strings.Contains(text, "pods"), strings.Contains(text, "耳机"):
			return "headphones"
		case strings.Contains(text, "phone"), strings.Contains(text, "手机"):
			return "phone"
		}
	}
	return "bluetooth"
}

var (
	bluetoothProperty       = windows.NewLazySystemDLL("setupapi.dll").NewProc("SetupDiGetDevicePropertyW")
	bluetoothCfg            = windows.NewLazySystemDLL("cfgmgr32.dll")
	getContainerProperties  = bluetoothCfg.NewProc("DevGetObjectProperties")
	freeContainerProperties = bluetoothCfg.NewProc("DevFreeObjectProperties")
	btContainerID           = bluetoothKey("{8C7ED206-3F8A-4827-B3AB-AE9E1FAEFC6C}", 2)
	btBattery               = bluetoothKey("{104EA319-6EE2-4701-BD47-8DDBF425BBE5}", 2)
	btConnected             = bluetoothKey("{83DA6326-97A6-4088-9453-A1923F573B29}", 15)
	btContainerConnected    = bluetoothKey("{78C34FC8-104A-4ACA-9EA4-524D52996E57}", 55)
	btCategories            = bluetoothKey("{78C34FC8-104A-4ACA-9EA4-524D52996E57}", 90)
)

func bluetoothKey(id string, pid windows.DEVPROPID) windows.DEVPROPKEY {
	guid, err := windows.GUIDFromString(id)
	if err != nil {
		panic(err)
	}
	return windows.DEVPROPKEY{FmtID: windows.DEVPROPGUID(guid), PID: pid}
}

// x/sys 的 SetupDiGetDeviceProperty 只解析字符串。这里仅接收固定长度的 GUID、BYTE 和 BOOLEAN。
func bluetoothValue(set windows.DevInfo, dev *windows.DevInfoData, key *windows.DEVPROPKEY, want windows.DEVPROPTYPE, dst unsafe.Pointer, size uintptr) bool {
	var typ windows.DEVPROPTYPE
	var n uint32
	ok, _, _ := bluetoothProperty.Call(uintptr(set), uintptr(unsafe.Pointer(dev)), uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(&typ)), uintptr(dst), size, uintptr(unsafe.Pointer(&n)), 0)
	return ok != 0 && typ == want && uintptr(n) == size
}

func readBluetoothDevices() ([]BluetoothDevice, error) {
	var nodes []bluetoothNode
	for _, bus := range []string{"BTHENUM", "BTHLE", "BTHLEDEVICE", "BTHHFENUM"} {
		set, err := windows.SetupDiGetClassDevsEx(nil, bus, 0, windows.DIGCF_PRESENT|windows.DIGCF_ALLCLASSES, 0, "")
		if err == windows.ERROR_INVALID_DATA || err == windows.ERROR_NOT_FOUND {
			continue
		}
		if err != nil {
			return nil, err
		}
		defer set.Close()
		for i := 0; ; i++ {
			dev, err := set.EnumDeviceInfo(i)
			if err == windows.ERROR_NO_MORE_ITEMS {
				break
			}
			if err != nil {
				return nil, err
			}
			instance, err := set.DeviceInstanceID(dev)
			if err != nil {
				continue
			}
			var container windows.GUID
			n := bluetoothNode{battery: -1}
			if bluetoothValue(set, dev, &btContainerID, windows.DEVPROP_TYPE_GUID, unsafe.Pointer(&container), 16) && container != (windows.GUID{}) {
				n.id = container.String()
			} else {
				n.id = instance
			}
			var value byte
			if bluetoothValue(set, dev, &btBattery, windows.DEVPROP_TYPE_BYTE, unsafe.Pointer(&value), 1) && value <= 100 {
				n.battery = int(value)
			}
			id := strings.ToUpper(instance)
			n.root = strings.HasPrefix(id, `BTHENUM\DEV_`) || strings.HasPrefix(id, `BTHLE\DEV_`)
			if n.root {
				name, _ := set.DeviceRegistryProperty(dev, windows.SPDRP_FRIENDLYNAME)
				n.name, _ = name.(string)
				n.connected = bluetoothValue(set, dev, &btConnected, windows.DEVPROP_TYPE_BOOLEAN, unsafe.Pointer(&value), 1) && value != 0
			}
			if n.root || n.battery >= 0 {
				nodes = append(nodes, n)
			}
		}
	}
	return connectedBluetooth(nodes, readBluetoothContainer), nil
}

// devpropdef.h: DEVPROPCOMPKEY / DEVPROPERTY。只查询当前蓝牙设备的连接状态与类别。
type btPropertyKey struct {
	key    windows.DEVPROPKEY
	store  uint32
	locale *uint16
}

type btProperty struct {
	compound btPropertyKey
	typ      windows.DEVPROPTYPE
	size     uint32
	data     unsafe.Pointer
}

func readBluetoothContainer(id string) (info bluetoothContainer) {
	if !strings.HasPrefix(id, "{") || getContainerProperties.Find() != nil || freeContainerProperties.Find() != nil {
		return
	}
	const deviceContainer = 2
	keys := [...]btPropertyKey{{key: btContainerConnected}, {key: btCategories}}
	wide, err := windows.UTF16PtrFromString(id)
	if err != nil {
		return
	}
	var props *btProperty
	var count uint32
	hr, _, _ := getContainerProperties.Call(deviceContainer, uintptr(unsafe.Pointer(wide)), 0, uintptr(len(keys)),
		uintptr(unsafe.Pointer(&keys[0])), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&props)))
	if int32(hr) < 0 || props == nil {
		return
	}
	defer freeContainerProperties.Call(uintptr(count), uintptr(unsafe.Pointer(props)))
	for _, p := range unsafe.Slice(props, count) {
		if p.data == nil {
			continue
		}
		switch p.compound.key {
		case btContainerConnected:
			if p.typ == windows.DEVPROP_TYPE_BOOLEAN && p.size == 1 {
				info.known, info.connected = true, *(*byte)(p.data) != 0
			}
		case btCategories:
			if p.typ == windows.DEVPROP_TYPE_STRING_LIST && p.size%2 == 0 {
				info.categories = stringFromCategories(unsafe.Slice((*uint16)(p.data), p.size/2))
			}
		}
	}
	return
}

func stringFromCategories(data []uint16) string {
	var categories []string
	for len(data) > 0 && data[0] != 0 {
		i := slices.Index(data, uint16(0))
		if i < 0 {
			break
		}
		categories = append(categories, windows.UTF16ToString(data[:i]))
		data = data[i+1:]
	}
	return strings.Join(categories, " ")
}
