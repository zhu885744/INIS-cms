package facade

/**
 * Webhook 异步投递队列（入队 + worker + 延迟重试 + 丢弃）
 *
 * 与 mail_queue 一样是非阻塞内存队列；区别是「先落库、后投递」：
 * worker 处理任务时先通过回调写一条 webhook_delivery(status=0)，再发 HTTP，
 * 这样即使进程在投递途中崩溃，后台也能看到这条记录，重启时由 restore()
 * 把 status=0 的记录重新入队。
 *
 * facade 包不能 import model（循环依赖），所以「查订阅 / 落库 / 更新结果」
 * 三件事都做成导出回调，由 model/webhook.go 的 init() 反向注入。未注入时
 * WebhookEnqueue 直接返回 false，业务侧不会 panic。
 */

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 队列默认参数（与 mail_queue 的口径一致，失败重试、有上限）
const (
	defaultWebhookQueueSize   = 1000
	defaultWebhookWorkers     = 4
	defaultWebhookRetryDelay  = 60 * time.Second
	defaultWebhookMaxAttempts = 5
	defaultWebhookTimeout     = 10 * time.Second
	defaultWebhookIdleWait    = time.Minute
)

// 投递状态（与 model 层的 WebhookDelivery* 同值；facade 不能 import model）
const (
	WebhookDeliveryStatusPending = 0
	WebhookDeliveryStatusSuccess = 1
	WebhookDeliveryStatusFailed  = 2
)

// WebhookTarget - 一个投递目标（facade 层纯数据，不含 model 依赖）
type WebhookTarget struct {
	ID     int
	URL    string
	Secret string
	Event  string
}

// WebhookPendingTask - 重启后待恢复的投递记录（由 model 层查询后回填）
type WebhookPendingTask struct {
	DeliveryID int64
	Target     WebhookTarget
	Payload    string
	Attempts   int
}

// 由 model 层注入的回调（参考 model.PushChatRevoke 的钩子模式）
var (
	WebhookFindByEvent    func(event string) []WebhookTarget
	WebhookDeliveryCreate func(target WebhookTarget, event, payload string) int64
	WebhookDeliveryUpdate func(deliveryId int64, status, attempts int, next int64, errText, response string)
	WebhookPendingList    func() []WebhookPendingTask
)

type webhookTask struct {
	Target     WebhookTarget
	Event      string
	Payload    string
	DeliveryID int64
	Attempts   int
	Next       time.Time
}

type webhookQueueStruct struct {
	mu     sync.Mutex
	tasks  []*webhookTask
	once   sync.Once
	signal chan struct{}

	// 统计（atomic 读写）
	sent    int64
	failed  int64
	dropped int64
	retries int64
}

var webhookQueue = &webhookQueueStruct{signal: make(chan struct{}, 1)}

// start - 拉起 worker（幂等），并做一次重启恢复
func (this *webhookQueueStruct) start() {
	this.once.Do(func() {
		for i := 0; i < defaultWebhookWorkers; i++ {
			go this.run()
		}
		go this.restore()
	})
}

// restore - 把已落库但未完成的投递记录重新入队
func (this *webhookQueueStruct) restore() {
	if WebhookPendingList == nil {
		return
	}
	items := WebhookPendingList()
	for _, item := range items {
		this.enqueue(&webhookTask{
			Target:     item.Target,
			Event:      item.Target.Event,
			Payload:    item.Payload,
			DeliveryID: item.DeliveryID,
			Attempts:   item.Attempts,
			Next:       time.Now(),
		})
	}
}

// WebhookEnqueue - 派发一个事件（非阻塞）
//
// 返回 false 表示「没有注入回调 / 序列化失败 / 队列满被丢弃」；
// 没有订阅方时返回 true（正常空操作），业务调用方无需关心。
func WebhookEnqueue(event string, payload any) bool {

	event = strings.TrimSpace(event)
	if event == "" {
		return false
	}

	webhookQueue.start()

	if WebhookFindByEvent == nil {
		Log.Warn(map[string]any{"event": event}, "Webhook 回调未注入，事件已忽略")
		return false
	}

	targets := WebhookFindByEvent(event)
	if len(targets) == 0 {
		return true
	}

	// 统一信封：event / timestamp / data，订阅方按 event 路由，按 timestamp 防重放
	envelope := map[string]any{
		"event":     event,
		"timestamp": time.Now().Unix(),
		"data":      payload,
	}
	body, err := json.Marshal(envelope)
	if err != nil {
		Log.Error(map[string]any{"event": event, "error": err.Error()}, "Webhook 事件序列化失败")
		return false
	}

	ok := true
	for _, target := range targets {
		task := &webhookTask{
			Target:  target,
			Event:   event,
			Payload: string(body),
			Next:    time.Now(),
		}
		if !webhookQueue.enqueue(task) {
			ok = false
		}
	}
	return ok
}

// enqueue - 非阻塞入队；满了直接丢弃并记日志
func (this *webhookQueueStruct) enqueue(task *webhookTask) bool {

	if task.Next.IsZero() {
		task.Next = time.Now()
	}

	this.mu.Lock()
	if len(this.tasks) >= defaultWebhookQueueSize {
		this.mu.Unlock()
		atomic.AddInt64(&this.dropped, 1)
		Log.Warn(map[string]any{
			"event": task.Event,
			"queue": len(this.tasks),
			"size":  defaultWebhookQueueSize,
		}, "Webhook 队列已满，丢弃本次投递")
		return false
	}
	this.tasks = append(this.tasks, task)
	this.mu.Unlock()

	this.wake()
	return true
}

// wake - 唤醒 worker（信号通道有缓冲，重复唤醒会被合并）
func (this *webhookQueueStruct) wake() {
	select {
	case this.signal <- struct{}{}:
	default:
	}
}

// pick - 取出下一个可投递任务（返回 nil 时 wait 为建议等待时长）
func (this *webhookQueueStruct) pick(now time.Time) (*webhookTask, time.Duration) {

	this.mu.Lock()
	defer this.mu.Unlock()

	if len(this.tasks) == 0 {
		return nil, defaultWebhookIdleWait
	}

	index := -1
	var nextDue time.Time
	for i, task := range this.tasks {
		if task.Next.After(now) {
			if nextDue.IsZero() || task.Next.Before(nextDue) {
				nextDue = task.Next
			}
			continue
		}
		if index < 0 || task.Next.Before(this.tasks[index].Next) {
			index = i
		}
	}

	if index >= 0 {
		task := this.tasks[index]
		this.tasks = append(this.tasks[:index], this.tasks[index+1:]...)
		return task, 0
	}

	return nil, nextDue.Sub(now)
}

// run - worker 主循环
func (this *webhookQueueStruct) run() {
	for {
		task, wait := this.pick(time.Now())
		if task == nil {
			if wait <= 0 {
				wait = defaultWebhookIdleWait
			}
			select {
			case <-this.signal:
			case <-time.After(wait):
			}
			continue
		}
		this.deliver(task)
	}
}

// deliver - 投递单个任务：先落库 → 发请求 → 成功/重试/失败
func (this *webhookQueueStruct) deliver(task *webhookTask) {

	defer func() {
		if r := recover(); r != nil {
			Log.Error(map[string]any{
				"panic": r,
				"event": task.Event,
			}, "Webhook 投递任务执行异常")
		}
	}()

	task.Attempts++

	// 先落库再投递：记录存在即代表本次投递已被受理
	if task.DeliveryID <= 0 && WebhookDeliveryCreate != nil {
		task.DeliveryID = WebhookDeliveryCreate(task.Target, task.Event, task.Payload)
	}

	status, response, err := Post(task.Target.URL, []byte(task.Payload), task.Target.Secret, defaultWebhookTimeout)

	errText := ""
	success := false
	if err != nil {
		errText = err.Error()
	} else if status < 200 || status >= 300 {
		errText = fmt.Sprintf("HTTP %d", status)
	} else {
		success = true
	}

	if success {
		atomic.AddInt64(&this.sent, 1)
		if WebhookDeliveryUpdate != nil {
			WebhookDeliveryUpdate(task.DeliveryID, WebhookDeliveryStatusSuccess, task.Attempts, 0, "", response)
		}
		return
	}

	// 达到最大尝试次数：标记失败并丢弃，避免死循环
	if task.Attempts >= defaultWebhookMaxAttempts {
		atomic.AddInt64(&this.failed, 1)
		if WebhookDeliveryUpdate != nil {
			WebhookDeliveryUpdate(task.DeliveryID, WebhookDeliveryStatusFailed, task.Attempts, 0, errText, response)
		}
		Log.Error(map[string]any{
			"event":      task.Event,
			"webhook_id": task.Target.ID,
			"attempts":   task.Attempts,
			"error":      errText,
		}, "Webhook 投递失败，已达最大尝试次数")
		return
	}

	// 延迟重试：保留同一个 deliveryId，Next 控制什么时候能再投递
	atomic.AddInt64(&this.retries, 1)
	task.Next = time.Now().Add(defaultWebhookRetryDelay)
	if WebhookDeliveryUpdate != nil {
		WebhookDeliveryUpdate(task.DeliveryID, WebhookDeliveryStatusPending, task.Attempts, task.Next.Unix(), errText, response)
	}
	this.enqueue(task)

	Log.Warn(map[string]any{
		"event":       task.Event,
		"webhook_id":  task.Target.ID,
		"attempts":    task.Attempts,
		"retry_after": defaultWebhookRetryDelay.String(),
		"error":       errText,
	}, "Webhook 投递失败，稍后重试")
}

// Stats - 队列运行状态（便于后台展示 / 排查）
func (this *webhookQueueStruct) Stats() map[string]any {

	this.mu.Lock()
	pending := len(this.tasks)
	this.mu.Unlock()

	return map[string]any{
		"pending":      pending,
		"size":         defaultWebhookQueueSize,
		"workers":      defaultWebhookWorkers,
		"retry_delay":  int(defaultWebhookRetryDelay.Seconds()),
		"max_attempts": defaultWebhookMaxAttempts,
		"timeout":      int(defaultWebhookTimeout.Seconds()),
		"sent":         atomic.LoadInt64(&this.sent),
		"failed":       atomic.LoadInt64(&this.failed),
		"dropped":      atomic.LoadInt64(&this.dropped),
		"retries":      atomic.LoadInt64(&this.retries),
	}
}

// WebhookQueueStats - 队列运行状态（包级入口）
func WebhookQueueStats() map[string]any {
	return webhookQueue.Stats()
}
