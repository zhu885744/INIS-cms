package timer

import (
	"inis/app/facade"
	"time"
)

type DeviceStruct struct{}

var Device *DeviceStruct

func (this *DeviceStruct) Run() {

	// 先执行一次
	go facade.Comm.Device()

	// 每30分钟执行一次
	every("device", 30*time.Minute, func() { _ = facade.Comm.Device() })
}
