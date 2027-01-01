package timer

import "inis/app/facade"

type LogStruct struct{}

var Log *LogStruct

func (this *LogStruct) Run() {

	// 每天凌晨 00:00:00 执行
	dailyAt("log-init", "0 0 0 * * *", facade.InitLog)
}
