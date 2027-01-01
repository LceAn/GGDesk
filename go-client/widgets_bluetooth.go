package main

// 只向图层和预览传递已连接设备的显示数据。蓝牙地址、容器 ID 不离开采集端。
type BluetoothDevice struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Battery int    `json:"battery"` // -1 表示没有上报，0 是有效的百分比
}

type BluetoothSnapshot struct {
	Devices     []BluetoothDevice `json:"devices"`
	Unavailable bool              `json:"unavailable"`
}
