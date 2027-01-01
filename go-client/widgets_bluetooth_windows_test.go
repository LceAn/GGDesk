//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"GGDeskGo/internal/plugin"
)

func TestBluetoothProfiles(t *testing.T) {
	nodes := []bluetoothNode{
		{id: "a", name: "Hands-Free", battery: 82},
		{id: "a", root: true, name: "Studio", battery: -1},
		{id: "a", root: true, name: "Studio LE", battery: -1},
		{id: "b", root: true, name: "Studio", battery: 0, connected: true},
		{id: "c", root: true, name: "键盘", battery: 255, connected: true},
		{id: "d", root: true, name: "已断开", battery: 90, connected: true},
		{id: "e", name: "单独的服务", battery: 90, connected: true},
		{id: "f", root: true, name: "仅配对", battery: 90},
		{id: "g", root: true, name: "音箱", battery: 100, connected: true},
	}
	got := connectedBluetooth(nodes, func(id string) bluetoothContainer {
		switch id {
		case "a":
			return bluetoothContainer{known: true, connected: true, categories: "Audio.Headphone"}
		case "b":
			return bluetoothContainer{categories: "Input.Mouse"}
		case "d":
			return bluetoothContainer{known: true, connected: false}
		}
		return bluetoothContainer{}
	})
	want := []BluetoothDevice{{"Studio", "mouse", 0}, {"Studio", "headphones", 82}, {"音箱", "speaker", 100}, {"键盘", "keyboard", -1}}
	if !slices.Equal(got, want) {
		t.Fatalf("devices = %+v", got)
	}
	data, err := json.Marshal(BluetoothSnapshot{Devices: got})
	if err != nil || strings.Contains(string(data), "Hands-Free") || !strings.Contains(string(data), `"battery":0`) {
		t.Fatal(string(data), err)
	}
}

func TestBluetoothPluginAndSettings(t *testing.T) {
	old, _ := parseWidgetSettings(`{"clock":true,"weather":true}`)
	if old.Bluetooth || !old.Clock || !old.Weather {
		t.Fatal(old)
	}
	old.Bluetooth = true
	restored, ok := parseWidgetSettings(encodeWidgetSettings(old))
	if !ok || restored != old || !slices.Equal(restored.enabledKinds(), []string{"clock", "weather", "bluetooth"}) {
		t.Fatal(restored)
	}
	if newDesktopRegistry(nil).allowWidgets(old).Bluetooth || !testDesktopRegistry(t).allowWidgets(old).Bluetooth {
		t.Fatal("registry gate")
	}
	raw := pluginFixture(t, plugin.Widgets)
	m, err := plugin.Parse(raw)
	if err != nil || !slices.Contains(m.Info(raw).Permissions, "bluetooth") {
		t.Fatal("permission missing", err)
	}
	m.ID = "demo.bluetooth"
	m.Tiles = []plugin.Tile{{ID: "bluetooth", Title: "蓝牙", Type: "bluetooth"}}
	raw, _ = json.Marshal(m)
	if _, err := plugin.Parse(raw); err == nil {
		t.Fatal("unexpected third-party Bluetooth access")
	}
}

func TestBluetoothRefresh(t *testing.T) {
	view, _ := sampleDesktop(t)
	s, shown, _ := newFenceTestService(t, view)
	now := s.now()
	s.now = func() time.Time { return now }
	calls, events := 0, 0
	level := 90
	s.readBluetooth = func() ([]BluetoothDevice, error) {
		calls++
		if level == -2 {
			return nil, errors.New("enumeration failed")
		}
		if level == -1 {
			return []BluetoothDevice{}, nil
		}
		return []BluetoothDevice{{"键盘", "keyboard", level}}, nil
	}
	s.onBluetooth = func(BluetoothSnapshot) { events++ }
	if s.state().WidgetBluetooth != nil || s.currentBluetooth() != nil || calls != 0 {
		t.Fatal("polled while off")
	}
	s.widgets.Bluetooth = true
	check := func(wantCalls, wantEvents int) {
		t.Helper()
		if err := s.refresh(); err != nil {
			t.Fatal(err)
		}
		state := s.state()
		if calls != wantCalls || events != wantEvents || len(*shown) != wantEvents {
			t.Fatalf("calls %d events %d redraws %d", calls, events, len(*shown))
		}
		req := (*shown)[len(*shown)-1]
		if len(req.widgets) != 1 || req.widgets[0].Kind != "bluetooth" || req.widgets[0].Title != "蓝牙电量" || req.bluetooth == nil ||
			req.bluetooth.Unavailable != state.WidgetBluetooth.Unavailable || !slices.Equal(req.bluetooth.Devices, state.WidgetBluetooth.Devices) {
			t.Fatalf("snapshot mismatch: %+v", state)
		}
	}
	check(1, 1)
	now = now.Add(3 * time.Second)
	check(1, 1)
	now = now.Add(bluetoothInterval)
	check(2, 1)
	level = 0
	now = now.Add(bluetoothInterval)
	check(3, 2)
	level = -1
	now = now.Add(bluetoothInterval)
	check(4, 3)
	if len(s.state().WidgetBluetooth.Devices) != 0 {
		t.Fatal("disconnected device still listed")
	}
	level = -2
	now = now.Add(bluetoothInterval)
	check(5, 4)
	if !s.state().WidgetBluetooth.Unavailable {
		t.Fatal("read error shown as disconnected")
	}
	s.shutdown()
	if s.currentBluetooth() != nil || calls != 5 {
		t.Fatal("polled after shutdown")
	}
}

func TestBluetoothWindowsProbe(t *testing.T) {
	if os.Getenv("GGDESK_BLUETOOTH_PROBE") != "1" {
		t.Skip("opt-in Windows hardware check")
	}
	devices, err := readBluetoothDevices()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("connected=%d", len(devices))
	for _, d := range devices {
		if d.Battery < -1 || d.Battery > 100 || d.Name == "" {
			t.Fatal("invalid device")
		}
	}
}

func TestBluetoothWindowPaging(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent, err := createFenceLayerWindow()
	if err != nil {
		t.Fatal(err)
	}
	defer procDestroyWindow.Call(parent)
	layer := &fenceLayerService{}
	defer layer.teardown()
	devices := []BluetoothDevice{{"Mouse", "mouse", 8}, {"Keyboard", "keyboard", 18}, {"Buds", "headphones", 80}, {"音箱", "speaker", 90}, {"手机", "phone", 100}}
	req := fenceLayerRequest{scale: 1, bluetooth: &BluetoothSnapshot{Devices: devices},
		widgets: []FenceWidget{{Kind: "bluetooth", Style: "glass", W: 294, H: 158, Locked: true}}}
	if err := layer.syncTiles(parent, req); err != nil {
		t.Fatal(err)
	}
	tile := layer.tiles["bluetooth"]
	send := user32.NewProc("SendMessageW")
	for _, expected := range []int{4, 0, 4} {
		send.Call(tile.hwnd, tileWheel, 120<<16, 0)
		if tile.offset != expected {
			t.Fatalf("page offset %d, want %d", tile.offset, expected)
		}
	}
	req.bluetooth = &BluetoothSnapshot{Devices: devices[:1]}
	if err := layer.syncTiles(parent, req); err != nil || tile.offset != 0 {
		t.Fatal("stale page after disconnect", err, tile.offset)
	}
}

func TestBluetoothCanvas(t *testing.T) {
	sample := []BluetoothDevice{{"Arc Mouse", "mouse", 8}, {"妙控键盘", "keyboard", 19}, {"Studio Pro", "headphones", 83}, {"音箱", "speaker", -1}, {"手机", "phone", 100}}
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		width, height := scaled(294, scale), scaled(158, scale)
		gap := scaled(12, scale)
		canvas, err := newFenceCanvas(2*width+3*gap, 3*height+4*gap)
		if err != nil {
			t.Fatal(err)
		}
		layer := &fenceLayerService{canvas: canvas}
		defer layer.teardown()
		canvas.clear()
		for i, tc := range []struct {
			style   string
			dark    bool
			devices []BluetoothDevice
		}{
			{"glass", false, sample[:3]}, {"glass", true, sample[:4]}, {"mint", false, sample[2:3]},
			{"ink", true, sample[3:]}, {"solid", false, nil}, {"ink", true, []BluetoothDevice{{"蓝牙设备名称很长时使用省略号", "bluetooth", 0}, {"手机", "phone", 100}}},
		} {
			w := FenceWidget{Kind: "bluetooth", Style: tc.style, X: gap + (i%2)*(width+gap), Y: gap + (i/2)*(height+gap), W: width, H: height}
			req := fenceLayerRequest{widgets: []FenceWidget{w}, scale: scale, dark: tc.dark, bluetooth: &BluetoothSnapshot{Devices: tc.devices}}
			if err := canvas.renderWidgets(req, layer); err != nil {
				t.Fatal(err)
			}
		}
		colors := map[fenceColor]int{}
		for y := 0; y < canvas.height; y++ {
			for x := 0; x < canvas.width; x++ {
				i := 4 * (y*canvas.width + x)
				c := fenceColor{canvas.bits[i+2], canvas.bits[i+1], canvas.bits[i]}
				if (x%(width+gap) < gap || y%(height+gap) < gap) && c.colorRef() != fenceKeyColor {
					t.Fatalf("drawing outside card at %d,%d", x, y)
				}
				colors[c]++
			}
		}
		for _, c := range []fenceColor{{24, 186, 94}, {65, 222, 124}, {241, 155, 29}, {246, 74, 69}} {
			if colors[c] < 10 {
				t.Errorf("scale %v: missing arc %+v", scale, c)
			}
		}
		if dir := os.Getenv("GGDESK_FENCE_DIR"); dir != "" {
			file := filepath.Join(dir, fmt.Sprintf("bluetooth-%d.png", int(scale*100)))
			if err := os.WriteFile(file, canvasCrop(canvas, 0, 0, canvas.width, canvas.height, 1), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
