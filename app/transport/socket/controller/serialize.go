package controller

import (
	"encoding/json"
	"fmt"
	"inis/config"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/spf13/cast"
)

var socket = websocket.Upgrader{
	// 读取存储空间大小
	ReadBufferSize: 1024,
	// 写入存储空间大小
	WriteBufferSize: 1024,
	// 来源校验：默认要求与请求同源，跨域部署请在 socket.allowed_origins 里显式放行
	//
	// 这里以前恒 return true：任意站点都能用浏览器连上来，
	// 配合「无 token 也放行」的握手，等于允许跨站窃听广播消息。
	CheckOrigin: func(request *http.Request) bool {
		return Hub.IsOriginAllowed(request.Header.Get("Origin"), request.Host)
	},
}

// 客户端是 websocket 连接和集线器之间的中间人。
type client struct {
	hub *hub
	// 客户端信息
	info *info
	// 出站消息的缓冲通道。
	send chan []byte
	// done - 连接关闭信号。
	//
	// 为什么不直接 close(send)：send 有多个投递方（广播、单播、私聊、离线补发），
	// 一旦关闭，任何还在途的 `send <- msg` 都会 panic。改成「关闭 done + 投递方 select」后，
	// 关闭与投递都安全，投递方也能立刻感知连接已断开。
	done   chan struct{}
	closed atomic.Bool
	// pongCh - 收到协议层 ping 后交给写协程回 pong。
	// gorilla/websocket 只允许一个写协程，读协程里直接 WriteMessage 会与写协程并发写。
	pongCh chan struct{}
	// websocket 连接。
	conn *websocket.Conn
	// 是否为管理员（用于系统状态的分级推送）
	isAdmin bool
	// 客户端 IP
	ip string
	// 用户名（登录用户昵称，访客为空）
	username string
	// 登录用户 ID（0 = 访客）。
	//
	// 用原子变量而不是直接改 info.ID：握手时带 Cookie 的连接是 user_<uid>，
	// 跨域场景下连接先落地成 guest_<uuid>、之后才发 {type:'auth'} 升级身份，
	// 这时 info.ID 不能再动（read/write goroutine 都在读它），但私聊必须知道「我是谁」，
	// 于是单独记一份 uid —— 投递目标仍按 uid 索引（见 hub.userClients）。
	uid atomic.Int64
	// 最后活跃时间（Unix 秒，原子操作避免并发读写竞争）
	lastActive atomic.Int64
	// 最后一次上报「正在输入」的时间（Unix 毫秒）
	//
	// 输入状态是高频事件（每敲几个字一次），必须服务端也节流：
	// 只靠前端节流，改一下客户端就能把 hub 的 notice 通道打满。
	lastTyping atomic.Int64
}

// push - 非阻塞投递一条出站消息
//
// 返回值表示“有没有进队列”：false 时由调用方决定是丢弃还是摘除连接。
// 刻意不 close(send)：投递方很多（广播 / 单播 / 私聊 / 离线补发 / 回 pong），
// 关闭 channel 会让在途写入直接 panic。
func (this *client) push(message []byte) bool {
	if this.closed.Load() {
		return false
	}

	select {
	case <-this.done:
		return false
	default:
	}

	select {
	case this.send <- message:
		return true
	case <-this.done:
		return false
	default:
		return false
	}
}

// signalPong 请求写协程回一个协议层 pong（缓冲 1，连续 ping 合并成一次）
func (this *client) signalPong() {
	select {
	case this.pongCh <- struct{}{}:
	default:
	}
}

// connSet - 同一个 uid 的所有在线连接（多端在线）
//
// 成员只由 hub goroutine 增删；其它 goroutine（HTTP 控制器查在线状态）只读，
// 因此内部用读写锁保护 map。
type connSet struct {
	mu      sync.RWMutex
	clients map[*client]struct{}
}

func newConnSet() *connSet {
	return &connSet{clients: make(map[*client]struct{})}
}

// add - 加入连接，返回当前连接数
func (set *connSet) add(client *client) int {
	set.mu.Lock()
	defer set.mu.Unlock()
	set.clients[client] = struct{}{}
	return len(set.clients)
}

// remove - 移除连接，返回剩余连接数
func (set *connSet) remove(client *client) int {
	set.mu.Lock()
	defer set.mu.Unlock()
	delete(set.clients, client)
	return len(set.clients)
}

// snapshot - 当前连接快照（推送时不要持锁遍历，避免写阻塞读）
func (set *connSet) snapshot() []*client {
	set.mu.RLock()
	defer set.mu.RUnlock()
	list := make([]*client, 0, len(set.clients))
	for client := range set.clients {
		list = append(list, client)
	}
	return list
}

// size - 当前连接数（在线判定）
func (set *connSet) size() int {
	set.mu.RLock()
	defer set.mu.RUnlock()
	return len(set.clients)
}

// 客户端信息结构体
type info struct {
	ID      string `json:"id"`
	To      string `json:"to"`
	Type    string `json:"type"`
	Content any    `json:"data"`
	MsgId   string `json:"msg_id,omitempty"`
}

// clientUpgrade 客户端身份升级请求（WebSocket 连接后通过 auth 消息鉴权升级）
type clientUpgrade struct {
	client   *client
	uid      int
	username string
	isAdmin  bool
}

type ackInfo struct {
	ID    string `json:"id"`
	MsgId string `json:"msg_id"`
	Type  string `json:"type"`
}

type pendingMessage struct {
	message []byte
	client  *client
	attempt int
	sentAt  time.Time
}

type clientState struct {
	clientId    string
	lastSeen    time.Time
	offlineMsgs []*offlineMessage
}

type offlineMessage struct {
	message []byte
	sentAt  time.Time
}

type rateLimit struct {
	timestamp time.Time
	count     int
}

type ipConnection struct {
	clientIds []string
	lastSeen  time.Time
}

type stats struct {
	totalConnections   int
	currentConnections int
	totalMessages      int64
	broadcastMessages  int64
	singleMessages     int64
	ackSuccess         int64
	ackFailed          int64
	offlineMessages    int64
	reconnectCount     int64
	rateLimitHits      int64
	ipLimitHits        int64
	// slowDrops - 慢消费者丢帧次数（出站队列满 / 连接已关闭）
	slowDrops      int64
	startTime      time.Time
	messageLatency []time.Duration
	maxLatency     time.Duration
	minLatency     time.Duration
	avgLatency     time.Duration
}

type securityConfig struct {
	blacklistedIPs    map[string]bool
	allowedOrigins    []string
	enableOriginCheck bool
	maxMessageSize    int
}

type chatSession struct {
	roomId       string
	participants []string
	lastMessage  time.Time
}

type messageStatus struct {
	msgId     string
	readBy    map[string]bool
	delivered map[string]bool
	sentAt    time.Time
}

// kickRequest 管理员踢下线请求
//
// 为什么不在 read goroutine 里直接处理：判断「发起者是否管理员」要读 client.isAdmin，
// 而它由 hub goroutine 在身份升级时写入（见 clientUpgrade），跨 goroutine 读会有数据竞争；
// 因此统一转交给 hub.run 处理（那里的 clients 与 isAdmin 都是同步的）。
type kickRequest struct {
	from *client // 发起者
	to   string  // 目标客户端 ID（user_1 / guest_xxx，见 middleware/app.go）
}

type privateMessage struct {
	from    string
	to      string
	content map[string]any
	msgId   string
	sentAt  time.Time
	status  string
}

// Hub 维护活跃客户端的集合，并将消息广播
type hub struct {
	clients              map[string]*client
	notice               chan []byte
	connect              chan *client
	close                chan *client
	status               chan map[string]any
	upgrade              chan *clientUpgrade
	kick                 chan *kickRequest
	pendingMessages      map[string]*pendingMessage
	ackTimeout           time.Duration
	maxRetries           int
	clientStates         map[string]*clientState
	offlineMsgTTL        time.Duration
	maxOfflineMsgs       int
	reconnectTimeout     time.Duration
	ipConnections        map[string]*ipConnection
	rateLimits           map[string]*rateLimit
	maxConnectionsPerIP  int
	maxMessagesPerMinute int
	stats                *stats
	security             *securityConfig
	chatSessions         map[string]*chatSession
	messageStatuses      map[string]*messageStatus
	// userClients - 登录用户 uid → 该用户在线的所有连接（多端在线）。
	//
	// 为什么需要它：clients 的 key 是客户端 ID，跨域（无 Cookie）握手时是 guest_<uuid>，
	// 认领身份后也不会改 key —— 用 clients["user_3"] 找不到人，私信就送不到。
	// 为什么是集合：同一个人可能手机 + 电脑同时在线，私聊要推给他的每一台设备。
	// 只由 hub goroutine 改变集合成员，其它 goroutine 通过 connSet 的读写锁读取。
	userClients sync.Map
	// 当前在线的管理员连接数（由 hub.run 在 connect / close / upgrade 时维护）。
	// 系统状态推送任务据此判断「是否有人在看」：无人在线就跳过采集，避免空转打数据库。
	// 用原子计数而不是直接读 clients —— clients 只在 hub goroutine 内读写，跨 goroutine 读会产生数据竞争。
	adminOnline atomic.Int64
	// IP临时封禁相关
	ipBanEnabled   bool
	ipBanThreshold int
	ipBanDuration  time.Duration
	ipBanRecords   map[string]*ipBanRecord
	// 跨实例消息（redis pub/sub 订阅侧投递进来，只做本地分发、不再二次发布，见 cluster.go）
	cluster     chan []byte
	clusterKick chan string
	// statusDirty - 在线列表已变更、待推送（只在 hub goroutine 内读写）
	//
	// 连接 / 断开 / 身份升级都会改变在线列表。原实现每次都立刻把「全量在线列表」
	// 推给所有人，单次重连的流量是 O(N²)：500 人在线时一次重连要序列化并下发
	// 500 条各含 500 个条目的消息。改为标脏 + 定时合并（statusTicker），
	// 同一时间窗口内的多次变更合并成一次推送。
	statusDirty bool
	// statusTicker - 在线状态的合并推送节奏
	statusTicker *time.Ticker
	// clientSnap - 在线客户端 ID 的只读快照（原子替换）
	//
	// clients 只允许 hub goroutine 读写；其它 goroutine（如 Online 控制器的
	// 统计方法）必须读这份快照，直接 range clients 会与 hub goroutine 形成数据竞争。
	clientSnap atomic.Pointer[[]string]
	// refresh 请求刷新在线状态（任意 goroutine 可投递，由 hub goroutine 处理）
	refresh chan struct{}
	// shutdown - 进程退出信号：由任意 goroutine 投递，hub goroutine 统一收尾
	shutdown chan struct{}
	// shutdownDone - 收尾完成的回执（缓冲 1，重复关闭不会阻塞）
	shutdownDone chan struct{}
	// sweepTicker - 旁路表的周期性清理节奏（见 sweepSideTables）
	sweepTicker *time.Ticker
	// sideMu - 保护下面这些「旁路表」
	//
	// rateLimits / ipConnections / ipBanRecords / stats / security 不是由 hub goroutine
	// 独占的：握手协程会写 ipConnections、每条连接的读协程会写 rateLimits、
	// 统计计数在多个协程里累加。此前完全无锁 —— 并发写 Go map 会直接 fatal
	// （runtime 错误不可 recover，一条连接就能把整个进程带走），这里统一加锁。
	// 临界区都很短（一次查找 + 自增），不会成为吞吐瓶颈。
	sideMu sync.Mutex
	// connWriteWait / connPongWait / connPingPeriod / connReadLimit - 连接级参数
	//
	// 原先都是包级常量：移动端弱网想放宽心跳得改代码重新编译，
	// max_message_size 改了也只对 ValidateMessage 生效（SetReadLimit 仍卡 1MB）。
	connWriteWait  time.Duration
	connPongWait   time.Duration
	connPingPeriod time.Duration
	connReadLimit  int64
	// maxConnections - 全站并发连接上限，0 表示不限（防止 fd 被慢连接打满）
	maxConnections int
	// compress - 是否启用 permessage-deflate（浏览器自动协商，文本消息省一半以上流量）
	compress bool
}

// IP封禁记录
type ipBanRecord struct {
	hits       int
	lastHit    time.Time
	bannedAt   time.Time
	isBanned   bool
	expireTime time.Time
}

var Hub = func() *hub {
	// 从 TOML 配置读取所有 socket 参数
	h := &hub{
		notice:               make(chan []byte),
		connect:              make(chan *client),
		close:                make(chan *client),
		status:               make(chan map[string]any),
		upgrade:              make(chan *clientUpgrade),
		kick:                 make(chan *kickRequest),
		clients:              make(map[string]*client),
		pendingMessages:      make(map[string]*pendingMessage),
		clientStates:         make(map[string]*clientState),
		ipConnections:        make(map[string]*ipConnection),
		rateLimits:           make(map[string]*rateLimit),
		chatSessions:         make(map[string]*chatSession),
		messageStatuses:      make(map[string]*messageStatus),
		ipBanRecords:         make(map[string]*ipBanRecord),
		cluster:              make(chan []byte, 1024),
		clusterKick:          make(chan string, 256),
		statusTicker:         time.NewTicker(2 * time.Second),
		sweepTicker:          time.NewTicker(time.Minute),
		refresh:              make(chan struct{}, 16),
		shutdown:             make(chan struct{}, 1),
		shutdownDone:         make(chan struct{}, 1),
		ackTimeout:           time.Duration(cast.ToInt(getSocketConfig("ack_timeout", 10))) * time.Second,
		maxRetries:           cast.ToInt(getSocketConfig("max_retries", 3)),
		offlineMsgTTL:        time.Duration(cast.ToInt(getSocketConfig("offline_msg_ttl", 300))) * time.Second,
		maxOfflineMsgs:       cast.ToInt(getSocketConfig("max_offline_msgs", 100)),
		reconnectTimeout:     time.Duration(cast.ToInt(getSocketConfig("reconnect_timeout", 30))) * time.Second,
		maxConnectionsPerIP:  cast.ToInt(getSocketConfig("max_connections_per_ip", 10)),
		maxMessagesPerMinute: cast.ToInt(getSocketConfig("max_messages_per_minute", 100)),
		ipBanEnabled:         cast.ToBool(getSocketConfig("enable_ip_ban", false)),
		ipBanThreshold:       cast.ToInt(getSocketConfig("ip_ban_threshold", 3)),
		ipBanDuration:        time.Duration(cast.ToInt(getSocketConfig("ip_ban_duration", 300))) * time.Second,
		connWriteWait:        time.Duration(cast.ToInt(getSocketConfig("write_timeout", 10))) * time.Second,
		connPongWait:         time.Duration(cast.ToInt(getSocketConfig("ping_timeout", 120))) * time.Second,
		connReadLimit:        int64(cast.ToInt(getSocketConfig("max_message_size", 1024*1024))),
		maxConnections:       cast.ToInt(getSocketConfig("max_connections", 0)),
		compress:             cast.ToBool(getSocketConfig("compress", true)),
		stats: &stats{
			startTime:  time.Now(),
			minLatency: time.Hour,
		},
		security: &securityConfig{
			blacklistedIPs:    make(map[string]bool),
			allowedOrigins:    cast.ToStringSlice(getSocketConfig("allowed_origins", []any{})),
			enableOriginCheck: cast.ToBool(getSocketConfig("enable_origin_check", true)),
			maxMessageSize:    cast.ToInt(getSocketConfig("max_message_size", 1024*1024)),
		},
	}

	// 兜底：配置写了 0 / 负数时回到默认值，避免心跳周期为 0 把 ticker 打崩
	if h.connWriteWait <= 0 {
		h.connWriteWait = writeWait
	}
	if h.connPongWait <= 0 {
		h.connPongWait = pongWait
	}
	if h.connReadLimit <= 0 {
		h.connReadLimit = maxMessageSize
	}
	if h.maxConnections < 0 {
		h.maxConnections = 0
	}
	h.connPingPeriod = h.connPongWait * 9 / 10

	return h
}()

func init() {
	// permessage-deflate 必须在握手前设置，且只能读一次配置
	socket.EnableCompression = Hub.compress
}

const (
	// Time allowed to write a message to the peer.
	writeWait = 10 * time.Second

	// Time allowed to read the next pong message from the peer.
	// 增加到120秒，给客户端更多响应时间
	pongWait = 120 * time.Second

	// Send pings to peer with this period. Must be less than pongWait.
	pingPeriod = (pongWait * 9) / 10

	// Maximum message size allowed from peer.
	maxMessageSize = 1024 * 1024
)

var (
	line  = []byte{'\n'}
	space = []byte{' '}
)

// getSocketConfig - 读取 [socket] 段的配置项
//
// 直接读底层 viper：utils.ViperResponse.Get 内部用 `!Is.Empty(result)` 判断
// 「有没有读到」，而 Is.Empty 把 bool 的 false 当成空值 —— 配置里写
// `debug = false` / `enable_origin_check = false` 会回退到默认值，开关永远关不掉。
func getSocketConfig(key string, defaultValue any) any {
	if config.AppToml == nil || config.AppToml.Viper == nil {
		return defaultValue
	}
	value := config.AppToml.Viper.Get("socket." + key)
	if value == nil {
		return defaultValue
	}
	return value
}

func socketLog(format string, args ...any) {
	debug := cast.ToBool(getSocketConfig("debug", false))
	if debug {
		fmt.Printf("[socket] "+format+"\n", args...)
	}
}

// checkIPBanLocked 检查IP是否被临时封禁（调用方需持有 sideMu）
func (hub *hub) checkIPBanLocked(ip string) bool {
	if !hub.ipBanEnabled {
		return false
	}
	if record, ok := hub.ipBanRecords[ip]; ok && record.isBanned {
		if time.Now().After(record.expireTime) {
			// 封禁到期，自动解封
			record.isBanned = false
			record.hits = 0
			socketLog("IP封禁到期自动解封: %s", ip)
			return false
		}
		socketLog("IP处于封禁中，拒绝连接: %s, 剩余时长: %.0f秒", ip, time.Until(record.expireTime).Seconds())
		return true
	}
	return false
}

// recordIPLimitHitLocked 记录IP超限次数，达到阈值时临时封禁（调用方需持有 sideMu）
func (hub *hub) recordIPLimitHitLocked(ip string) {
	hub.stats.ipLimitHits++
	if !hub.ipBanEnabled {
		return
	}
	now := time.Now()
	if record, ok := hub.ipBanRecords[ip]; ok {
		record.hits++
		record.lastHit = now
		if record.hits >= hub.ipBanThreshold && !record.isBanned {
			record.isBanned = true
			record.bannedAt = now
			record.expireTime = now.Add(hub.ipBanDuration)
			socketLog("IP已达超限阈值，临时封禁: %s, 时长: %.0f秒", ip, hub.ipBanDuration.Seconds())
		}
	} else {
		hub.ipBanRecords[ip] = &ipBanRecord{
			hits:    1,
			lastHit: now,
		}
	}
}

func (hub *hub) checkIPLimit(ip string) bool {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	// 先检查是否被封禁
	if hub.checkIPBanLocked(ip) {
		return false
	}
	if conn, ok := hub.ipConnections[ip]; ok {
		if len(conn.clientIds) >= hub.maxConnectionsPerIP {
			socketLog("IP连接数超限: %s, 当前连接数: %d", ip, len(conn.clientIds))
			hub.recordIPLimitHitLocked(ip)
			return false
		}
	}
	return true
}

func (hub *hub) addIPConnection(ip string, clientId string) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	if conn, ok := hub.ipConnections[ip]; ok {
		conn.clientIds = append(conn.clientIds, clientId)
		conn.lastSeen = time.Now()
	} else {
		hub.ipConnections[ip] = &ipConnection{
			clientIds: []string{clientId},
			lastSeen:  time.Now(),
		}
	}
}

func (hub *hub) removeIPConnection(ip string, clientId string) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	if conn, ok := hub.ipConnections[ip]; ok {
		for i, id := range conn.clientIds {
			if id == clientId {
				conn.clientIds = append(conn.clientIds[:i], conn.clientIds[i+1:]...)
				break
			}
		}
		if len(conn.clientIds) == 0 {
			delete(hub.ipConnections, ip)
		}
	}
}

// dropRateLimit - 连接断开时清掉它的限流计数，避免每来一个访客就留一条永远不删的记录
func (hub *hub) dropRateLimit(clientId string) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()
	delete(hub.rateLimits, clientId)
}

func (hub *hub) checkRateLimit(clientId string) bool {
	now := time.Now()

	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	if rl, ok := hub.rateLimits[clientId]; ok {
		if now.Sub(rl.timestamp) < time.Minute {
			if rl.count >= hub.maxMessagesPerMinute {
				socketLog("消息频率超限: %s, 每分钟消息数: %d", clientId, rl.count)
				hub.stats.rateLimitHits++
				return false
			}
			rl.count++
		} else {
			rl.timestamp = now
			rl.count = 1
		}
	} else {
		hub.rateLimits[clientId] = &rateLimit{
			timestamp: now,
			count:     1,
		}
	}
	return true
}

// sweepSideTables - 周期性回收旁路表里的过期记录
//
// 这些表此前只增不减：限流表（每个连接一条）、IP 封禁记录（每次超限一条）、
// 私信回执状态（每条私信一条）。长期运行 + 访客不断换 IP，内存会一直涨。
func (hub *hub) sweepSideTables(now time.Time) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	// 限流窗口只有一分钟，超过两分钟的条目已无意义（正常情况下断连时也会删）
	for id, rl := range hub.rateLimits {
		if now.Sub(rl.timestamp) > 2*time.Minute {
			delete(hub.rateLimits, id)
		}
	}

	// IP 封禁：已封的到点删除；只记录过超限次数的，冷静期过后也删
	for ip, record := range hub.ipBanRecords {
		if record.isBanned {
			if now.After(record.expireTime) {
				delete(hub.ipBanRecords, ip)
			}
			continue
		}
		if !record.lastHit.IsZero() && now.Sub(record.lastHit) > 10*time.Minute {
			delete(hub.ipBanRecords, ip)
		}
	}

	// 旧版逐条已读回执只在前端做统计用，十分钟前的记录不会再被读取
	for id, status := range hub.messageStatuses {
		if now.Sub(status.sentAt) > 10*time.Minute {
			delete(hub.messageStatuses, id)
		}
	}

	// 会话摘要：一小时没有新消息的两人会话没有意义
	for id, session := range hub.chatSessions {
		if now.Sub(session.lastMessage) > time.Hour {
			delete(hub.chatSessions, id)
		}
	}
}

func (hub *hub) recordConnection() {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	hub.stats.totalConnections++
	hub.stats.currentConnections = len(hub.clients)
}

func (hub *hub) recordDisconnection() {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	hub.stats.currentConnections = len(hub.clients)
}

func (hub *hub) recordMessage(msgType string) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	hub.stats.totalMessages++
	if msgType == "broadcast" {
		hub.stats.broadcastMessages++
	} else if msgType == "single" {
		hub.stats.singleMessages++
	}
}

func (hub *hub) recordAck(success bool) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	if success {
		hub.stats.ackSuccess++
	} else {
		hub.stats.ackFailed++
	}
}

func (hub *hub) recordOfflineMessage() {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	hub.stats.offlineMessages++
}

func (hub *hub) recordReconnect() {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	hub.stats.reconnectCount++
}

func (hub *hub) recordLatency(latency time.Duration) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	// 采样窗口封顶：这个切片以前只 append 不裁剪，长时间运行会一直涨
	if len(hub.stats.messageLatency) >= 1024 {
		hub.stats.messageLatency = hub.stats.messageLatency[1:]
	}
	hub.stats.messageLatency = append(hub.stats.messageLatency, latency)
	if latency > hub.stats.maxLatency {
		hub.stats.maxLatency = latency
	}
	if latency < hub.stats.minLatency {
		hub.stats.minLatency = latency
	}
	if len(hub.stats.messageLatency) > 0 {
		total := time.Duration(0)
		for _, l := range hub.stats.messageLatency {
			total += l
		}
		hub.stats.avgLatency = total / time.Duration(len(hub.stats.messageLatency))
	}
}

// recordSlowDrop - 记录一次「出站队列满 / 连接已关闭」导致的丢帧
func (hub *hub) recordSlowDrop() {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	hub.stats.slowDrops++
}

// setMessageStatus - 写入私信回执状态（唯一写入口，避免与清理协程并发写 map）
func (hub *hub) setMessageStatus(msgId string, status *messageStatus) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	hub.messageStatuses[msgId] = status
}

func (hub *hub) GetStats() map[string]any {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	uptime := time.Since(hub.stats.startTime)
	return map[string]any{
		"uptime":              uptime.String(),
		"total_connections":   hub.stats.totalConnections,
		"current_connections": hub.stats.currentConnections,
		"total_messages":      hub.stats.totalMessages,
		"broadcast_messages":  hub.stats.broadcastMessages,
		"single_messages":     hub.stats.singleMessages,
		"ack_success":         hub.stats.ackSuccess,
		"ack_failed":          hub.stats.ackFailed,
		"offline_messages":    hub.stats.offlineMessages,
		"reconnect_count":     hub.stats.reconnectCount,
		"rate_limit_hits":     hub.stats.rateLimitHits,
		"ip_limit_hits":       hub.stats.ipLimitHits,
		"slow_drops":          hub.stats.slowDrops,
		"max_latency":         hub.stats.maxLatency.String(),
		"min_latency":         hub.stats.minLatency.String(),
		"avg_latency":         hub.stats.avgLatency.String(),
	}
}

func (hub *hub) AddToBlacklist(ip string) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	hub.security.blacklistedIPs[ip] = true
	socketLog("IP已加入黑名单: %s", ip)
}

func (hub *hub) RemoveFromBlacklist(ip string) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	delete(hub.security.blacklistedIPs, ip)
	socketLog("IP已从黑名单移除: %s", ip)
}

func (hub *hub) IsBlacklisted(ip string) bool {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	return hub.security.blacklistedIPs[ip]
}

func (hub *hub) AddAllowedOrigin(origin string) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	for _, o := range hub.security.allowedOrigins {
		if o == origin {
			return
		}
	}
	hub.security.allowedOrigins = append(hub.security.allowedOrigins, origin)
	socketLog("已添加允许的Origin: %s", origin)
}

func (hub *hub) RemoveAllowedOrigin(origin string) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	for i, o := range hub.security.allowedOrigins {
		if o == origin {
			hub.security.allowedOrigins = append(hub.security.allowedOrigins[:i], hub.security.allowedOrigins[i+1:]...)
			socketLog("已移除允许的Origin: %s", origin)
			return
		}
	}
}

// IsOriginAllowed - 是否允许该来源建立 WebSocket 连接
//
// 规则：
//  1. 没有 Origin 头 → 放行（curl / 服务端互调等非浏览器客户端）
//  2. 显式关闭校验（socket.enable_origin_check = false）→ 放行，兼容已有反代方案
//  3. 命中 socket.allowed_origins 白名单（支持 "*"）→ 放行
//  4. 其余要求 Origin 的 host 与请求 Host 同源
func (hub *hub) IsOriginAllowed(origin, host string) bool {
	if origin == "" {
		return true
	}

	hub.sideMu.Lock()
	enabled := hub.security.enableOriginCheck
	origins := append([]string(nil), hub.security.allowedOrigins...)
	hub.sideMu.Unlock()

	if !enabled {
		return true
	}

	for _, item := range origins {
		if item == "*" || strings.EqualFold(item, origin) {
			return true
		}
	}

	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}

	return strings.EqualFold(parsed.Host, host)
}

func (hub *hub) ValidateMessage(message []byte) (bool, string) {
	if len(message) > hub.security.maxMessageSize {
		return false, "消息超过最大长度限制"
	}

	if !json.Valid(message) {
		return false, "无效的JSON格式"
	}

	var content map[string]any
	if err := json.Unmarshal(message, &content); err != nil {
		return false, "JSON解析失败"
	}

	if _, ok := content["type"]; !ok {
		return false, "缺少必需字段: type"
	}

	msgType := cast.ToString(content["type"])
	// typing - 「正在输入」：纯瞬时状态，不走中继结构（见 client.relayTyping），
	// 所以只在这里放行，不需要 to（群聊广播）也允许带 to（私聊定向）
	allowedTypes := []string{"broadcast", "single", "private", "ack", "status", "read", "ping", "pong", "notification", "auth", "typing"}
	found := false
	for _, t := range allowedTypes {
		if t == msgType {
			found = true
			break
		}
	}
	if !found {
		return false, "不允许的消息类型: " + msgType
	}

	if msgType == "single" || msgType == "private" {
		if _, ok := content["to"]; !ok {
			return false, "私聊消息缺少必需字段: to"
		}
	}

	return true, ""
}

func (hub *hub) GetOrCreateChatSession(user1, user2 string) string {
	if user1 > user2 {
		user1, user2 = user2, user1
	}
	roomId := user1 + "_" + user2

	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	if session, ok := hub.chatSessions[roomId]; ok {
		session.lastMessage = time.Now()
	} else {
		hub.chatSessions[roomId] = &chatSession{
			roomId:       roomId,
			participants: []string{user1, user2},
			lastMessage:  time.Now(),
		}
	}

	return roomId
}

// SendPrivateMessage - 服务端主动发一条私信
//
// 不直接读 hub.clients：那张表只允许 hub goroutine 访问，
// 这里统一投递到 notice 通道，由 dispatch 的 private 分支按 uid 扇出、处理离线缓存。
func (hub *hub) SendPrivateMessage(from, to string, content map[string]any) (string, error) {
	msgId := guid()

	data, err := json.Marshal(map[string]any{
		"id":     from,
		"to":     to,
		"type":   "private",
		"msg_id": msgId,
		"data":   content,
	})
	if err != nil {
		return "", err
	}

	hub.notice <- data
	return msgId, nil
}

func (hub *hub) MarkMessageRead(msgId, userId string) {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	if status, ok := hub.messageStatuses[msgId]; ok {
		status.readBy[userId] = true
	}
}

func (hub *hub) GetUnreadCount(userId string) int {
	hub.sideMu.Lock()
	defer hub.sideMu.Unlock()

	count := 0
	for _, status := range hub.messageStatuses {
		if !status.readBy[userId] {
			for _, participant := range hub.chatSessions {
				for _, p := range participant.participants {
					if p == userId {
						count++
						break
					}
				}
			}
		}
	}
	return count
}

func (hub *hub) GetChatHistory(user1, user2 string, limit int) []*privateMessage {
	var history []*privateMessage
	return history
}
