# config 表配置项

数据库 `config` 表一条记录一个 `key`，字段：

| 字段 | 类型 | 说明 |
| :--- | :--- | :--- |
| `id` | int | 主键 |
| `key` | varchar(32) | 唯一键，配置项标识 |
| `value` | text | 多数作为开关（`"0"` / `"1"`） |
| `json` | longtext | 配置本体，查询时 `AfterFind` 自动解码成对象 |
| `text` | longtext | 少量附加数据（如 `ALLOW_REGISTER.text` 存新用户默认权限组 ID） |
| `remark` | varchar | 后台展示说明 |
| `create_time` / `update_time` / `delete_time` | int | 公共字段（软删除） |

配置项由 `app/model/config.go` 的 `InitConfig()` 在启动时播种：`key` 不存在才创建，已存在不动。另有部分 key 由各模块自行维护（不在播种数组里）。

> 非 root 查询过滤 `SYSTEM_%` 前缀；`SITE_INFO` / `SITE_MENUS` 等公开 key 前台可读。

## 一、系统与安全

| Key | value | JSON 字段 | 用途 |
| :--- | :--- | :--- | :--- |
| `SYSTEM_API_KEY` | `0` | — | API KEY 校验总开关 |
| `SYSTEM_API_KEY_LOCAL` | `1` | — | 开启校验后放行本站同源 / 内网请求（默认开，否则内嵌前端全 403） |
| `SYSTEM_QPS` | `1` | `point=120`、`global=600` | 单接口 / 全局每秒请求上限 |
| `SYSTEM_QPS_BLOCK` | `0` | `count=200`、`second="60 * 60"` | 超阈值自动封禁（次数 / 窗口） |
| `SYSTEM_WAF` | `1` | `mode="observe"`、`rules{xss,sqli,traversal,bad_ua,sensitive_path}`、`exempt_paths=[]` | 内置 WAF：`observe` 只记录，`block` 拦截；规则可开关，路径可豁免 |

## 二、站点通用（跨主题）

| Key | JSON 字段 | 用途 |
| :--- | :--- | :--- |
| `SITE_INFO` | `title`、`keyword`、`description`、`avatar`、`favicon`、`date`、`copy{code,link}`、`police{code,link}`、`auth_dialog_agreement{enabled,user_agreement_content,privacy_agreement_content}` | 网站基本信息 / 备案 / 登录协议；所有主题共用，从旧 `Mellow_functions` 迁入 |
| `SITE_MENUS` | `menu_groups[]`（每组 `{id,key,name,icon,primary,items[]}`）、`custom_menus[]`、`custom_nav_links` | 菜单组与主菜单拍平结果；Mellow 导航栏固定取 `key=main` 的组；从旧 `Mellow_functions` 迁入 |
| `Mellow_functions` | `float_buttons`、`sidebar`、`layout`、`theme_settings`、`default_avatars`、`upload_webp_mode` 等 | Mellow 主题专属配置（悬浮按钮、侧栏、布局、主题设置值、上传设置等） |
| `SYSTEM_THEME_PACK` | `key`（当前主题包 key） | 当前启用的主题包；由主题管理页写入，决定静态资源来源 |
| `SYSTEM_THEME` | 配色 token | 站点配色（非主题包） |

## 三、账号与内容规则

| Key | value | JSON 字段 | 用途 |
| :--- | :--- | :--- | :--- |
| `ALLOW_REGISTER` | `1` | `email_domain_mode`（off/whitelist/blacklist）、`email_whitelist[]`、`email_blacklist[]`、`verify_mode`（none/manual）、`welcome_message`、`welcome_email` | 注册开关与扩展；`text` 另存新用户默认权限组 ID |
| `SYSTEM_ACCOUNT_CHANGE` | `0` | `enabled`、`cooldown_days`、`require_contact`、`require_verify` | 用户名修改规则（默认关闭） |
| `SYSTEM_MAIL_NOTIFY` | `1` | `enabled`、`admin_email`、`scenes{...}` | 统一邮件通知（各场景开关 + 管理员收件邮箱） |
| `SYSTEM_CAPTCHA` | — | 按模块 | 验证码配置（登录 / 注册 / 评论等场景） |
| `SYSTEM_OAUTH` | — | 按平台 | 第三方登录配置 |
| `PAGE` | — | `editor`、`comment{allow,show}`、`audit` | 独立页面配置 |
| `ARTICLE` | — | `editor`、`comment{allow,show}`、`audit` | 文章配置 |
| `MOMENTS` | — | `editor`、`comment{allow,show}`、`audit` | 动态配置 |
| `DOCS` | — | `comment{allow,show}` | 文档模块配置；优先级 `COMMENT.allow < DOCS.comment < 项目 CommentEnabled` |
| `COMMENT` | — | `audit`、`allow`、`rate_limit{enabled,max_count,time_window}`、`max_length`、`require_chinese`、`sensitive_filter`、`sensitive_words[]` | 评论配置（邮件开关已并入 `SYSTEM_MAIL_NOTIFY`） |
| `LINKS` | — | `audit` | 友链审核开关 |

## 四、成长与激励

| Key | JSON 字段（每项 `{name,value,daily_limit}`） | 用途 |
| :--- | :--- | :--- |
| `SYSTEM_EXP_RULES` | `like`、`collect`、`visit`、`share`、`login`、`comment`、`moments`、`article-create`、`article-like`、`article-collect`、`comment-create`、`comment-like` | 经验值规则（签到已独立） |
| `SYSTEM_INTEGRAL_RULES` | `login`、`article-create`、`comment`、`moments` | 积分规则 |
| `SYSTEM_CHECKIN_RULES` | `enabled`、`name`、`reset_hour`、`notice`、`tips[]`、`base[]`、`streak`、`cycle`、`milestones[]`、`monthly[]`、`random[]`、`makeup` | 每日签到（奖励项由奖励引擎发放） |
| `SYSTEM_DECORATION` | `currency`、`title.presets` | 装扮商城（头像框 / 头衔） |

## 五、运维与其他

| Key | value | JSON 字段 | 用途 |
| :--- | :--- | :--- | :--- |
| `SYSTEM_ALERT_THRESHOLD` | `0` | `enabled`、`cpu`、`mem`、`disk`、`cooldown` | 资源告警阈值（数据统计页） |
| `ROOM_AUTO_CLEAR` | — | `days`、`last_time`、`last_count` | 公共群聊自动清空（默认 3 天） |
| `ROOM_MAX_MEMBERS_RULES` | — | 按规则 | 群聊人数上限规则 |

## 迁移与下线

- `SYSTEM_QPS_NOTIFY`：早期预留的封禁通知（从未真正发送），已由 `removeDeprecatedConfigs()` 清理。
- `SYSTEM_CHECKIN_RULES` 的 `check-in` 残留：由 `cleanupLegacyCheckinRules()` 从经验 / 积分规则里清除。
- `Mellow_functions` 的站点通用字段：由 `migrateSiteInfo()` / `migrateSiteMenus()` 在启动时幂等迁到 `SITE_INFO` / `SITE_MENUS`，并从旧 json 删除。

## 相关接口

读写统一走 `config` 控制器，见 [站点配置接口.md](../api/站点配置 接口文档.md)。非 root 只能改非 `SYSTEM_%` 的 key。
