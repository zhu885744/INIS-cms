# 公共群聊 接口文档

## 接口概述

`room` 控制器用于公共大厅与用户自建群聊：房间资料、历史消息、发言、内容分享、撤回、删除、禁言与自动清空配置。`room_id` 缺省时为公共大厅（`1`），所有登录用户都能发言，管理动作按群主 / 管理员 / 超级管理员分级。

### 接口类型说明

本文档不含基础接口，全部为业务接口：

| 接口类型 | 说明 |
| :--- | :--- |
| **查询接口** | info、messages、mutes、auto-clear |
| **用户写入** | send、share、revoke、delete |
| **管理写入** | mute、unmute、update、auto-clear |

### 权限说明

规则表里全部登记为 `type=login`，登录即可通过中间件；管理动作的判定在控制器内，走 `model.IsRootAdmin`（`root` 权限组且持有 `all` 规则）：

| 接口 | 门槛 |
| :--- | :--- |
| `info`、`messages`、`send`、`revoke`、`delete` | 登录 |
| `mute`、`unmute`、`mutes`、`update`、`auto-clear`（GET 与 PUT） | **仅超级管理员** |

非超级管理员调用管理接口返回 `403`，错误信息为「无权限：仅超级管理员可执行该操作！」。

### 数据表

| 表名 | 说明 |
| :--- | :--- |
| `chat_rooms` | 房间资料：`id = 1` 为官方大厅，其余为用户自建群 |
| `chat_room_messages` | 群聊消息，`id` 即游标 `seq` |
| `chat_room_mutes` | 禁言记录，`room_id = 1` 为群聊作用域，`room_id = 0` 为私信作用域 |
| `chat_room_message_deletes` | 「按人隐藏」记录，删除一条消息只写这里 |

### 字段说明

房间对象（`info` 的 `data.room`、`update` 的 `data`）：

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | int | 房间 ID；`1` 为公共大厅 |
| `name` | string | 名称，最长 60 字符 |
| `description` | string | 简介，最长 255 字符 |
| `avatar` | string | 头像地址，最长 255 字符 |
| `status` | int | `1` 正常 / `0` 关闭；关闭后只能看历史、不能发言 |
| `room_no` | string | 群号：6 位数字，唯一，建群自动分配（大厅也有），用于搜索加群 |
| `mute_all` | int | 全群禁言：`1` 开启后仅群主与管理员可发言 |
| `rate_limit` | int | 每分钟发言上限，`0` 表示不限 |
| `join_question` | string | 入群问题（`join_type` 为 4 / 5 时生效，对所有人返回） |
| `join_answer` | string | 入群问题答案；**只在 `room/info` 里对能管理该群的人返回** |
| `member_count` | int | 成员数（大厅为 0） |
| `max_members` | int | 人数上限；大厅为 `0`（不限），自建群按群主等级解锁 |
| `create_time` | int64 | 创建时间戳 |
| `update_time` | int64 | 更新时间戳 |

消息对象（`send`、`revoke` 的 `data`，以及 `messages` 的数组元素）：

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | int | 消息 ID |
| `seq` | int | 与 `id` 相同，作为去重与断线补拉的游标 |
| `room_id` | int | 房间 ID |
| `uid` | int | 发送者 UID |
| `msg_type` | string | `text` / `image` / `share` |
| `content` | string | 文本内容、图片地址；`share` 时为卡片 JSON |
| `share` | object | 分享卡片，非 `share` 消息为 `null`；字段见 [私信文档的分享卡片](./chat.md#字段说明) |
| `is_revoked` | int | `0` 正常 / `1` 已撤回 |
| `revoke_uid` | int | 撤回操作人：本人或管理员 |
| `revoke_time` | int64 | 撤回时间戳，未撤回为 `0` |
| `client_msg_id` | string | 客户端幂等键 |
| `quote` | object | 引用快照，无引用为 `null`；结构见下表 |
| `create_time` | int64 | 发送时间戳 |
| `user` | object | 发送者公开资料：`id` / `nickname` / `avatar` / `description` / `title` |

引用快照 `quote`：

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | int | 被引用消息 ID |
| `uid` | int | 被引用消息的发送者 |
| `msg_type` | string | 被引用消息的类型 |
| `content` | string | 被引用消息的摘要快照 |

`user` 由服务端按批补齐（一次 `IN` 查询），前端不需要再按 `uid` 逐个查用户。

### 接口一览

| 方法 | 路径 | 权限 | 说明 |
| :--- | :--- | :--- | :--- |
| GET | `/api/room/info` | 登录 | 房间资料与我的状态 |
| GET | `/api/room/messages` | 登录 | 历史消息 / 断线补拉 |
| POST | `/api/room/send` | 登录 | 发言 |
| POST | `/api/room/share` | 登录 | 分享文章 / 页面 / 动态 / 用户到群聊 |
| POST | `/api/room/revoke` | 登录 | 撤回消息 |
| POST | `/api/room/delete` | 登录 | 删除消息（只对自己） |
| POST | `/api/room/mute` | 超级管理员 | 禁言 |
| POST | `/api/room/unmute` | 超级管理员 | 解除禁言 |
| GET | `/api/room/mutes` | 超级管理员 | 禁言名单 |
| PUT | `/api/room/update` | 超级管理员 | 修改房间资料 |
| GET | `/api/room/auto-clear` | 超级管理员 | 读取自动清空配置 |
| PUT | `/api/room/auto-clear` | 超级管理员 | 保存自动清空间隔 |
| GET | `/api/room/limits` | 登录 | 群人数上限 / 群主等级 / 禁言与频率状态 |
| POST | `/api/room/upgrade-members` | 群主 | 按群主等级升级人数上限 |
| POST | `/api/room/mute-all` | 群主 / 管理员 | 全群禁言开关 |
| PUT | `/api/room/rate-limit` | 群主 / 管理员 | 保存每分钟发言上限 |
| GET | `/api/room/limit-rules` | 超级管理员 | 读取人数门槛档位表 |
| PUT | `/api/room/limit-rules` | 超级管理员 | 保存人数门槛档位表 |
| POST | `/api/room/set-members` | 超级管理员 | 手动设置单群人数上限 |

---

## 状态码规范

| 状态码 | 说明 | 使用场景 |
| :--- | :--- | :--- |
| 200 | 请求成功 | 查询、发言、撤回、管理操作成功 |
| 400 | 请求错误 | 参数缺失、内容为空或超长、被禁言、房间已关闭、配置值不在选项内 |
| 401 | 未授权 | 未登录或 token 无效 |
| 403 | 禁止访问 | 非超级管理员调用管理接口，或撤回他人未过期消息 |
| 404 | 数据不存在 | 房间不存在 |
| 405 | 方法不允许 | 方法名不在允许表内，或对 `/api/room` 使用 `DELETE` |

`GET` 接口额外返回 `Cache-Control: no-store`，否则管理员改名后其他人仍看到旧名字。

---

## 接口列表

### 1. 房间资料与我的状态 [info]

- **接口类型**: 查询接口
- **请求方式**: `GET`
- **请求地址**: `/api/room/info`
- **权限**: 登录
- **说明**: 房间资料、是否管理员、是否被禁言

**请求参数**: 无

**响应字段**:

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `data.room` | object | 房间对象 |
| `data.is_admin` | bool | 当前登录用户是否超级管理员 |
| `data.muted` | bool | 当前登录用户是否处于禁言中 |
| `data.muted_until` | int64 | 解禁时间戳，`0` 表示永久禁言或未禁言 |
| `data.uid` | int | 当前登录用户 UID |

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "查询成功！",
  "data": {
    "room": {
      "id": 1,
      "name": "公共群聊",
      "description": "全站用户都在这里",
      "avatar": "https://example.com/room/1.jpg",
      "status": 1,
      "create_time": 1761000000,
      "update_time": 1762876800
    },
    "is_admin": false,
    "muted": false,
    "muted_until": 0,
    "uid": 7
  }
}
```

`muted` 为 `true` 且 `muted_until` 为 `0` 时表示永久禁言；大于 `0` 时需按时间戳格式化为「MM-DD HH:mm」展示。

---

### 2. 历史消息 [messages]

- **接口类型**: 查询接口
- **请求方式**: `GET`
- **请求地址**: `/api/room/messages`
- **权限**: 登录
- **说明**: 两种用法——`before_id` 往前翻页，`after_seq` 断线补拉

**请求参数**:

| 参数名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `before_id` | int | 否 | 只取 ID 小于该值的消息；`0` 或省略表示取最新一页 |
| `after_seq` | int | 否 | 只取 `seq` 大于该值的消息，用于断线补拉；大于 0 时优先于 `before_id` |
| `limit` | int | 否 | 每页条数，默认 30，上限 100 |

**响应字段**:

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `data.data` | array | 消息对象数组 |
| `data.has_more` | bool | 是否还有更多 |
| `data.last_seq` | int | 仅补拉模式返回，本批最大 `seq` |

翻页模式的响应：

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "查询成功！",
  "data": {
    "data": [
      {
        "id": 9821,
        "seq": 9821,
        "room_id": 1,
        "uid": 7,
        "msg_type": "text",
        "content": "@林深 你上来一下",
        "is_revoked": 0,
        "revoke_uid": 0,
        "revoke_time": 0,
        "client_msg_id": "r-1762876800123",
        "quote": null,
        "create_time": 1762876801,
        "user": {
          "id": 7,
          "nickname": "青野",
          "avatar": "https://example.com/avatar/7.jpg",
          "description": "",
          "title": ""
        }
      }
    ],
    "has_more": true
  }
}
```

补拉模式的响应多一个 `last_seq`：

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "查询成功！",
  "data": {
    "data": [],
    "last_seq": 9821,
    "has_more": false
  }
}
```

---

### 3. 发言 [send]

- **接口类型**: 写入接口
- **请求方式**: `POST`
- **请求地址**: `/api/room/send`
- **权限**: 登录
- **说明**: 写入一条消息、全员广播，并按需推送 @ 提及

**请求参数**:

| 参数名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `content` | string | 是 | 文本内容或图片地址，最长 2000 字符（按字符计） |
| `msg_type` | string | 否 | `text` / `image`，默认 `text` |
| `client_msg_id` | string | 否 | 客户端幂等键，最长 64 字符 |
| `quote_id` | int | 否 | 被引用消息 ID，`0` 表示不引用 |
| `mention_uids` | int[] | 否 | @ 提及的用户 UID 数组，最多 5 个 |

**响应字段**:

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `data` | object | 消息对象，含 `user` |

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "发送成功！",
  "data": {
    "id": 9822,
    "seq": 9822,
    "room_id": 1,
    "uid": 1,
    "msg_type": "text",
    "content": "@青野 收到，我看看",
    "is_revoked": 0,
    "revoke_uid": 0,
    "revoke_time": 0,
    "client_msg_id": "r-1762876900456",
    "quote": {
      "id": 9821,
      "uid": 7,
      "msg_type": "text",
      "content": "@林深 你上来一下"
    },
    "create_time": 1762876901,
    "user": {
      "id": 1,
      "nickname": "林深",
      "avatar": "https://example.com/avatar/1.jpg",
      "description": "写字的人",
      "title": ""
    }
  }
}
```

发言前会依次校验：房间存在且 `status = 1`、本人未被禁言、内容非空且不超长、`msg_type` 合法、图片地址合法、敏感词放行。任一不通过返回 `400`。

`mention_uids` 的规则：

| 规则 | 说明 |
| :--- | :--- |
| 去重与限量 | 服务端去重、剔除 `0` 与负数，只取前 5 个，多传的部分静默丢弃 |
| 剔除自己 | 提及自己不会产生任何推送 |
| 昵称核验 | 批量查出被提及用户的真实昵称，**正文必须包含「@昵称」**才推送；否则丢弃 |
| 推送方式 | 被提及者收到 `chat_mention` 事件，不进/离线不补 |

昵称核验是防刷的关键：客户端可以伪造 `mention_uids`，但无法伪造「正文里出现对方昵称」，两者不一致时不推送。

---

### 4. 撤回消息 [revoke]

- **接口类型**: 写入接口
- **请求方式**: `POST`
- **请求地址**: `/api/room/revoke`
- **权限**: 登录
- **说明**: 本人撤回限 2 分钟内；超级管理员不限时间与发送者

**请求参数**:

| 参数名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `msg_id` | int | 是 | 消息 ID |

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "已撤回！",
  "data": {
    "id": 9822,
    "seq": 9822,
    "room_id": 1,
    "uid": 1,
    "msg_type": "text",
    "content": "",
    "is_revoked": 1,
    "revoke_uid": 1,
    "revoke_time": 1762876920,
    "client_msg_id": "r-1762876900456",
    "quote": null,
    "create_time": 1762876901,
    "user": {
      "id": 1,
      "nickname": "林深",
      "avatar": "https://example.com/avatar/1.jpg",
      "description": "写字的人",
      "title": ""
    }
  }
}
```

撤回只清内容、保留这一行，时间线不会凭空少一条。`revoke_uid` 记录实际操作人：本人撤回时等于发送者，管理员撤回时是管理员 UID。同时向全房广播 `room_revoke`。

---

### 5. 删除消息 [delete]

- **接口类型**: 写入接口
- **请求方式**: `POST`
- **请求地址**: `/api/room/delete`
- **权限**: 登录
- **说明**: 删除一条消息，只对本人生效

**请求参数**:

| 参数名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `msg_id` | int | 是 | 消息 ID |

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "已删除！",
  "data": {
    "msg_id": 9822
  }
}
```

与撤回的区别：不删表、不改内容、不广播，只写一条隐藏记录。同账号的其它在线设备会收到推给自己的 `room_delete`，据此就地移除气泡。群聊不支持整段删除，`DELETE /api/room` 返回 `405`，历史由自动清空任务处理。

---

### 6. 禁言 [mute]

- **接口类型**: 管理写入
- **请求方式**: `POST`
- **请求地址**: `/api/room/mute`
- **权限**: 超级管理员
- **说明**: 禁言指定用户，可设时长与原因

**请求参数**:

| 参数名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `uid` | int | 是 | 被禁言用户 UID |
| `minutes` | int | 否 | 禁言分钟数，`0` 表示永久，上限 525600（一年） |
| `reason` | string | 否 | 禁言原因，最长 120 字符 |

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "已禁言！",
  "data": {
    "uid": 7,
    "until": 1762963200,
    "reason": "刷屏"
  }
}
```

限制条件：不能禁言自己、不能禁言其他超级管理员，两者都返回 `400`。`minutes` 为负数按 `0`（永久）处理，超过 525600 按上限截断。禁言成功后向全房广播 `room_mute`，被禁言者若正开着群聊，输入框立刻变为「已禁言」。

---

### 7. 解除禁言 [unmute]

- **接口类型**: 管理写入
- **请求方式**: `POST`
- **请求地址**: `/api/room/unmute`
- **权限**: 超级管理员
- **说明**: 解除群聊禁言

**请求参数**:

| 参数名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `uid` | int | 是 | 被禁言用户 UID |

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "已解除禁言！",
  "data": {
    "uid": 7
  }
}
```

本接口只解除群聊作用域（`room_id = 1`）。需要同时解除私信禁言时用后台的 `chat-admin/unmute`，那里不传 `scope` 会两处一起解除。

---

### 8. 禁言名单 [mutes]

- **接口类型**: 查询接口
- **请求方式**: `GET`
- **请求地址**: `/api/room/mutes`
- **权限**: 超级管理员
- **说明**: 生效中的群聊禁言记录，最多 100 条

**请求参数**: 无

**响应字段**:

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `data.data` | array | 禁言记录数组 |
| `data.data[].id` | int | 记录 ID |
| `data.data[].uid` | int | 被禁言用户 UID |
| `data.data[].until` | int64 | 解禁时间戳，`0` 表示永久 |
| `data.data[].reason` | string | 禁言原因 |
| `data.data[].operator_uid` | int | 操作人 UID |
| `data.data[].create_time` | int64 | 禁言时间戳 |
| `data.data[].user` | object | 被禁言用户公开资料 |

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "查询成功！",
  "data": {
    "data": [
      {
        "id": 4,
        "uid": 7,
        "until": 0,
        "reason": "刷屏",
        "operator_uid": 1,
        "create_time": 1762876800,
        "user": {
          "id": 7,
          "nickname": "青野",
          "avatar": "https://example.com/avatar/7.jpg",
          "description": "",
          "title": ""
        }
      }
    ]
  }
}
```

已到期的记录不在列表里展示，但数据行保留，不做后台清理。

---

### 9. 修改房间资料 [update]

- **接口类型**: 管理写入
- **请求方式**: `PUT`
- **请求地址**: `/api/room/update`
- **权限**: 超级管理员
- **说明**: 修改名称、简介、头像、开关状态

**请求参数**:

| 参数名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `name` | string | 否 | 名称，非空且最长 60 字符 |
| `description` | string | 否 | 简介，最长 255 字符 |
| `avatar` | string | 否 | 头像地址，最长 255 字符 |
| `status` | int | 否 | `1` 正常 / `0` 关闭 |

未传的字段保持原值。`name` 传空串返回 `400`「群聊名称不能为空！」。

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "修改成功！",
  "data": {
    "id": 1,
    "name": "公共群聊",
    "description": "随便聊聊",
    "avatar": "https://example.com/room/1.jpg",
    "status": 1,
    "create_time": 1761000000,
    "update_time": 1762876800
  }
}
```

修改成功后向全房广播 `room_update`，开着的页面立刻换掉标题与头像。

---

### 10. 读取自动清空配置 [auto-clear]

- **接口类型**: 查询接口
- **请求方式**: `GET`
- **请求地址**: `/api/room/auto-clear`
- **权限**: 超级管理员
- **说明**: 读取清空间隔、上次清空时间与下次清空时间

**请求参数**: 无

**响应字段**:

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `data.days` | int | 清空间隔（天） |
| `data.last_time` | int64 | 上次清空时间戳，`0` 表示尚未清空过 |
| `data.last_count` | int64 | 上次清空的条数 |
| `data.next_time` | int64 | 下次清空时间戳，`last_time` 为 `0` 时返回 `0` |
| `data.interval` | int64 | 间隔秒数，等于 `days * 86400` |
| `data.options` | int[] | 后台下拉可选值：`1` / `3` / `7` / `30` / `182` / `365` |

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "查询成功！",
  "data": {
    "days": 3,
    "last_time": 1762700000,
    "last_count": 512,
    "next_time": 1762959200,
    "options": [1, 3, 7, 30, 182, 365],
    "interval": 259200
  }
}
```

本接口只读配置，不触发删除。真正的清空由定时任务执行，按 `last_time + days` 判断是否到期，重启或多实例都不会重置节奏。

---

### 11. 保存自动清空间隔 [auto-clear]

- **接口类型**: 管理写入
- **请求方式**: `PUT`
- **请求地址**: `/api/room/auto-clear`
- **权限**: 超级管理员
- **说明**: 保存清空间隔（天），返回最新配置

**请求参数**:

| 参数名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `days` | int | 是 | 清空间隔，只接受 `1` / `3` / `7` / `30` / `182` / `365` |

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "保存成功！",
  "data": {
    "days": 7,
    "last_time": 1762700000,
    "last_count": 512,
    "next_time": 1763304800,
    "options": [1, 3, 7, 30, 182, 365],
    "interval": 604800
  }
}
```

`days` 不在选项内（含 `0`）返回 `400`，避免把「每隔 0 天清一次」写进库。保存不清空数据、不重置 `last_time`：换间隔只影响「从上次清空起算」的下一轮。

---

### 12. 分享内容到群聊 [share]

- **接口类型**: 用户写入
- **请求方式**: `POST`
- **请求地址**: `/api/room/share`
- **权限**: 登录
- **说明**: 把文章 / 独立页面 / 动态 / 用户以卡片形式发到群聊，落库后按房间广播

**请求参数**:

| 参数名 | 类型 | 必填 | 说明 |
| :--- | :--- | :--- | :--- |
| `room_id` | int | 否 | 群 ID，缺省为公共大厅 `1` |
| `kind` | string | 是 | `article` / `page` / `moment` / `user` |
| `id` | int | 是 | 对应内容 ID |
| `client_msg_id` | string | 否 | 客户端幂等键，最长 64 字符 |

卡片内容由服务端按 `kind + id` 回查生成（字段见 [私信文档的分享卡片](./chat.md#字段说明)），客户端无法伪造文案与链接。

**成功响应** (200):

```json
{
  "code": 200,
  "msg": "已发送！",
  "data": {
    "id": 9021,
    "seq": 9021,
    "room_id": 1,
    "uid": 1,
    "msg_type": "share",
    "content": "{\"kind\":\"moment\",\"id\":7,\"title\":\"...\",\"url\":\"/moments/7\"}",
    "share": { "kind": "moment", "id": 7, "title": "今天的晚霞…", "url": "/moments/7" },
    "client_msg_id": "",
    "quote": null,
    "create_time": 1762876901,
    "user": { "id": 1, "nickname": "竹虚", "avatar": "" }
  }
}
```

发言门槛与 [发言 [send]](#3-发言-send) 一致：非成员、被禁言、全群禁言（非管理员）、房间关闭都会被拒；同样占用每分钟发言上限，避免用分享卡片刷屏。

---

## 特殊说明

### 1. 实时广播与离线兜底

群聊事件走 `/socket` 全员广播，与私信的定向推送分开：

| `type` | 触发时机 | 携带数据 |
| :--- | :--- | :--- |
| `room` | 有人发言 | 消息对象 |
| `room_revoke` | 撤回（本人或管理员） | 消息对象 |
| `room_delete` | 本人在其它设备删除 | `id`（私推给自己） |
| `room_update` | 房间资料变更 | 房间对象 |
| `room_mute` / `room_unmute` | 禁言 / 解禁 | `uid`、`until`、`reason` |
| `room_typing` | 有人正在输入 | `uid` |
| `chat_mention` | 有人 @ 了我 | `room_id`、`message_id`、`from_uid`、`preview` |

`room_typing` 与 `chat_mention` 是瞬时事件，不入库、不缓存，离线期间不补。事件字段与上行格式见 [WebSocket 文档](../socket.md)。

### 2. 在线成员

`/socket` 的 `status` 事件携带 `online_users`，每项含 `id`、`uid`、`name`、`ip`、`last_active`。跨域连接在鉴权升级后连接 ID 仍是 `guest_xxx`，**按 `uid` 而不是 `id` 聚合在线成员**，并跳过 `uid = 0` 的匿名连接。

### 3. 禁言与私信共用一张表

`chat_room_mutes` 通过 `room_id` 区分作用域：`1` 为群聊，`0`（`ChatMuteDM`）为私信。前台 `room/mute` 只写群聊作用域，后台 `chat-admin/mute` 一次写两条，两处一起失效。私信发送时会先查 `room_id = 0` 的禁言记录，被禁言者哪怕与对方互关也发不出去。

### 4. 自动清空

定时任务按间隔清空群聊消息，私信不在清理范围内。`last_time` 为 `0` 时首次启动会填入当前时间，避免一上线就把历史清掉。

### 5. 群号、全群禁言、发言频率与人数上限

**群号**：`chat_rooms.room_no`，6 位数字、全局唯一，建群时分配（大厅也有）。启动时会把没有群号的存量群补一遍，再建唯一索引。`GET /api/room/list?scope=discover&keyword=…` 对群号做**精确**匹配、对群名做模糊匹配；带关键词时不再排除「我已加入」的群，由返回的 `joined` 标记告诉前端。

**全群禁言**：`POST /api/room/mute-all`，参数 `enabled`。开启后 `Send` 只放行群主与管理员（控制器层 `RoomCanModerate` 判定），普通成员发消息返回 `400`。大厅只有超级管理员能开。与 `status = 0`（关闭群聊）不同：关闭是连历史入口都停，全群禁言只是不说话。

**发言频率**：`PUT /api/room/rate-limit`，参数 `limit`（`0` = 不限，上限 100；前端档位 0 / 5 / 10 / 20 / 50）。计数用「缓存按分钟自增」（key 含 unix 分钟，TTL 120 秒），缓存不可用时退回统计最近 60 秒的消息数；被内容校验、幂等命中、引用校验挡下的请求不占配额。

**人数上限**：按**群主等级**解锁，档位表存 `config` 表的 `ROOM_MAX_MEMBERS_RULES`（默认 `0 级 → 200`、`5 级 → 500`、`10 级 → 1000`），后台「群聊管理 → 人数门槛」可增删改。默认档位压在 0/5/10，是因为站点等级不一定开到 20 级，门槛高于最高等级的那一档永远解锁不了。

- 建群时按群主当时的等级取上限；
- `POST /api/room/upgrade-members` 让群主把上限升到当前等级可解锁值（**只能升不能降**）；
- `POST /api/room/set-members` 让超级管理员直接改任意群的上限（`0` = 不限，可越过档位）。

### 6. 入群方式（6 种）

`chat_rooms.join_type` 决定怎么进群：

| 值 | 方式 | 行为 |
| :--- | :--- | :--- |
| 0 | 自由加入 | 点一下直接进群 |
| 1 | 需要审批 | 提交申请（可留言），群主 / 管理员审批 |
| 2 | 仅限邀请 | 不出现在发现页，只能由群主邀请或凭邀请码加入 |
| 3 | 验证消息 + 审批 | 必须填写验证消息（≥ 2 字），群主 / 管理员审批 |
| 4 | 回答问题 + 审批 | 必须回答 `join_question`，群主 / 管理员对照答案人工判断 |
| 5 | 答对问题直接加入 | 回答必须与 `join_answer` 一致（忽略大小写与首尾空白），答对直接入群 |

- 4 / 5 的题目存在 `chat_rooms.join_question`，对所有人返回（不然没法回答）；`join_answer` 只对能管理该群的人返回，普通成员与游客拿不到。
- `POST room/join` 新增 `answer` 参数（4 / 5 使用）；`message` 在 3 下是必填的验证消息。
- 申请记录 `chat_room_join_requests` 新增 `answer` 字段。`GET room/requests` 里，4 的 `message` 存的是「问题快照」、`answer` 是用户填的回答 —— 群主之后改题，旧申请仍能看懂当时问的是什么。
- 5 的答案往往很短，等同门禁密码：同一用户在同一群 **10 分钟内最多尝试 5 次**（缓存计数），超限返回「回答错误次数过多」。
- 3 / 4 / 5 若题目或答案没配好，会退化为普通审批（1），避免把所有人挡在门外。

### 7. 相关文档

- [WebSocket 文档](../socket.md)
- [用户私聊 接口文档](./chat.md)
- [接口文档撰写规范](../接口文档撰写规范.md)
