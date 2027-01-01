/**
 * 后台路由（独立 admin 构建使用）
 *
 * 从原单入口 router/index.js 原样迁出：路径仍以 /admin 开头，方便后台内部
 * 所有既有绝对链接、菜单与书签继续工作。站点构建不再引用本文件。
 */

export default [
  {
    path: '/admin',
    component: () => import('@/views/manage/Layout.vue'),
    // requiresAdmin：进入后台前必须回后端确认一次「有没有后台页面权限」，
    // 只靠组件内的 setup 检查不够（localStorage 里的 user 可能是旧快照，也可能被手工改过）
    meta: { auth: true, requiresAdmin: true },
    children: [
      { path: '', redirect: '/admin/dashboard' },
      { path: 'dashboard', name: 'admin-dashboard', component: () => import('@/views/manage/Dashboard.vue'), meta: { title: '概览' } },
      // ==================== 文章管理 ====================
      // AdminHub 负责标签页，子路由承载具体功能；列表页外层 Articles.vue 还带统计卡片
      {
        path: 'article',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'article' },
        meta: { title: '文章管理' },
        children: [
          {
            path: '',
            component: () => import('@/views/content/Articles.vue'),
            children: [
              { path: '', name: 'admin-article', component: () => import('@/views/content/ArticleList.vue'), meta: { title: '文章管理' } }
            ]
          },
          { path: 'group', name: 'admin-article-group', component: () => import('@/views/content/ArticleGroup.vue'), meta: { title: '文章分类' } },
          { path: 'write', name: 'admin-article-write', component: () => import('@/views/content/ArticleWrite.vue'), meta: { title: '撰写文章' } },
          { path: 'edit/:id', name: 'admin-article-edit', component: () => import('@/views/content/ArticleWrite.vue'), meta: { title: '编辑文章' } }
        ]
      },
      // ==================== 用户管理 ====================
      {
        path: 'users',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'users' },
        meta: { title: '用户管理' },
        children: [
          {
            path: '',
            component: () => import('@/views/account/Users.vue'),
            children: [
              { path: '', name: 'admin-users', component: () => import('@/views/account/UserList.vue'), meta: { title: '用户管理' } }
            ]
          },
          { path: 'certifications', name: 'admin-certifications', component: () => import('@/views/account/Certifications.vue'), meta: { title: '用户认证' } },
          { path: 'cert-types', name: 'admin-cert-types', component: () => import('@/views/account/CertTypes.vue'), meta: { title: '认证类型' } },
          { path: 'level', name: 'admin-level', component: () => import('@/views/account/Level.vue'), meta: { title: '等级管理' } },
          { path: 'exp', name: 'admin-exp', component: () => import('@/views/account/Exp.vue'), meta: { title: '经验管理' } },
          { path: 'badges', name: 'admin-badges', component: () => import('@/views/account/Badges.vue'), meta: { title: '勋章管理' } },
          // 个人资料：用户管理的附属页（不带 id 看自己，带 id 看他人），继承「用户管理」权限
          { path: 'profile/:id?', name: 'admin-profile', component: () => import('@/views/account/UserProfile.vue'), meta: { title: '个人资料' } }
        ]
      },
      // ==================== 评论管理 ====================
      {
        path: 'comment',
        component: () => import('@/views/content/Comments.vue'),
        meta: { title: '评论管理' },
        children: [
          { path: '', name: 'admin-comment', component: () => import('@/views/content/CommentList.vue'), meta: { title: '评论管理' } }
        ]
      },
      // ==================== 动态管理 ====================
      // 与文章一致：独立一级入口 /admin/moments，外层 Moments.vue 带统计卡片
      {
        path: 'moments',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'moments' },
        meta: { title: '动态管理' },
        children: [
          {
            path: '',
            component: () => import('@/views/content/Moments.vue'),
            children: [
              { path: '', name: 'admin-moments', component: () => import('@/views/content/MomentList.vue'), meta: { title: '动态管理' } }
            ]
          }
        ]
      },
      // ==================== 内容管理 ====================
      {
        path: 'content',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'content' },
        meta: { title: '内容管理' },
        children: [
          { path: '', redirect: '/admin/content/placard' },
          // 动态已独立到 /admin/moments：旧地址保留重定向，书签不会断
          { path: 'moments', redirect: '/admin/moments' },
          { path: 'placard', name: 'admin-placard', component: () => import('@/views/content/Placard.vue'), meta: { title: '公告管理' } },
          { path: 'banner', name: 'admin-banner', component: () => import('@/views/content/Banner.vue'), meta: { title: '轮播管理' } },
          { path: 'tags', name: 'admin-tags', component: () => import('@/views/content/TagList.vue'), meta: { title: '话题管理' } }
        ]
      },
      // ==================== 独立页面 ====================
      {
        path: 'pages',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'pages' },
        meta: { title: '独立页面' },
        children: [
          { path: '', name: 'admin-pages', component: () => import('@/views/content/PageList.vue'), meta: { title: '独立页面' } },
          { path: 'write', name: 'admin-pages-write', component: () => import('@/views/content/PageWrite.vue'), meta: { title: '撰写独立页面' } },
          { path: 'edit/:id', name: 'admin-pages-edit', component: () => import('@/views/content/PageWrite.vue'), meta: { title: '编辑独立页面' } }
        ]
      },
      // ==================== 文档库 ====================
      // 文档站管理：文档库（项目列表） → 项目内目录/页面 → 独立整页编辑器
      // 三层平级路由：adminMenuOfPath() 会把它们都归到「文档库」，共用一个权限点
      { path: 'docs', name: 'admin-docs', component: () => import('@/views/content/DocsLibrary.vue'), meta: { title: '文档库' } },
      { path: 'docs/:slug', name: 'admin-docs-project', component: () => import('@/views/content/Docs.vue'), meta: { title: '文档管理' } },
      { path: 'docs/:slug/write', name: 'admin-docs-write', component: () => import('@/views/content/DocsWrite.vue'), meta: { title: '新建文档' } },
      { path: 'docs/:slug/:id/edit', name: 'admin-docs-edit', component: () => import('@/views/content/DocsWrite.vue'), meta: { title: '编辑文档' } },
      // ==================== 商城管理 ====================
      {
        path: 'goods',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'goods' },
        meta: { title: '商城管理' },
        children: [
          { path: '', name: 'admin-goods', component: () => import('@/views/account/Goods.vue'), meta: { title: '商品管理' } },
          { path: 'integral', name: 'admin-integral', component: () => import('@/views/account/Integral.vue'), meta: { title: '积分管理' } },
          { path: 'decoration', name: 'admin-decoration', component: () => import('@/views/account/Decoration.vue'), meta: { title: '装扮管理' } },
          { path: 'checkin', name: 'admin-checkin', component: () => import('@/views/account/Checkin.vue'), meta: { title: '签到管理' } }
        ]
      },
      // ==================== 消息通知 ====================
      { path: 'message', name: 'admin-message', component: () => import('@/views/community/Message.vue'), meta: { title: '消息管理' } },
      // ==================== 聊天管理 ====================
      // 私信 / 公共群聊：命中词库的留证审核（chat-moderation）+ 群聊运营（room）
      {
        path: 'chat',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'chat' },
        meta: { title: '聊天管理' },
        children: [
          { path: '', redirect: '/admin/chat/conversations' },
          { path: 'conversations', name: 'admin-chat-conversations', component: () => import('@/views/community/ChatConversations.vue'), meta: { title: '私信会话' } },
          { path: 'moderation', name: 'admin-chat-moderation', component: () => import('@/views/community/ChatModeration.vue'), meta: { title: '聊天审核' } },
          // 「群聊消息」已并入「群聊管理」（点群卡片看消息），旧地址直接重定向，别让收藏夹里的链接 404
          { path: 'room', redirect: '/admin/chat/groups' },
          { path: 'groups', name: 'admin-chat-groups', component: () => import('@/views/community/RoomGroups.vue'), meta: { title: '群聊管理' } },
          { path: 'mutes', name: 'admin-chat-mutes', component: () => import('@/views/community/RoomMutes.vue'), meta: { title: '禁言名单' } },
          // 「群聊设置」只针对公共大厅，已并入大厅的详情弹窗（群聊管理里点大厅卡片）
          { path: 'settings', redirect: '/admin/chat/groups' }
        ]
      },
      // ==================== 举报管理 ====================
      { path: 'reports', name: 'admin-reports', component: () => import('@/views/community/Reports.vue'), meta: { title: '举报管理' } },
      // ==================== 友链管理 ====================
      {
        path: 'links',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'links' },
        meta: { title: '友链管理' },
        children: [
          {
            path: '',
            component: () => import('@/views/content/Links.vue'),
            children: [
              { path: '', name: 'admin-links', component: () => import('@/views/content/LinkList.vue'), meta: { title: '友链管理' } }
            ]
          },
          { path: 'group', name: 'admin-links-group', component: () => import('@/views/content/LinkGroup.vue'), meta: { title: '友链分组' } }
        ]
      },
      // ==================== 附件管理 ====================
      { path: 'attachment', name: 'admin-attachment', component: () => import('@/views/content/Attachment.vue'), meta: { title: '附件管理' } },
      // ==================== 数据统计 ====================
      { path: 'stats', name: 'admin-stats', component: () => import('@/views/system/Stats.vue'), meta: { title: '数据统计' } },
      // ==================== 主题管理 ====================
      // 安装 / 启停 themes/<key> 前端产物；一级菜单，独立页面权限点 /admin/themes
      // （配色仍在「系统配置 → 主题配色」里）
      { path: 'themes', name: 'admin-theme-packs', component: () => import('@/views/system/ThemePacks.vue'), meta: { title: '主题管理' } },
      // ==================== 系统配置 ====================
      {
        path: 'system',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'system' },
        meta: { title: '系统配置' },
        children: [
          { path: '', name: 'admin-system', component: () => import('@/views/system/SystemConfig.vue'), meta: { title: '系统设置' } },
          { path: 'theme', name: 'admin-theme', component: () => import('@/views/system/Theme.vue'), meta: { title: '主题配色' } }
        ]
      },
      // ==================== 安全中心 ====================
      {
        path: 'security',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'security' },
        meta: { title: '安全中心' },
        children: [
          // 默认落在「内容审核」：敏感词库与云端机审是安全中心最常看的日常页面
          { path: '', redirect: '/admin/security/content' },
          // 内容审核：敏感词库 + 云端机审（原在「系统配置 → 互动配置」下，合并到安全域）
          {
            path: 'content',
            name: 'admin-security-content',
            component: () => import('@/views/system/security/ContentSecurity.vue'),
            meta: { title: '内容审核' }
          },
          // WAF 与防护：WAF / 密钥校验 / QPS / 自动封禁 / 滑块（原「安全与限流」已并入本页）
          {
            path: 'waf',
            name: 'admin-security-waf',
            component: () => import('@/views/system/security/WafSecurity.vue'),
            meta: { title: 'WAF 与防护' }
          },
          { path: 'rules', name: 'admin-auth-rules', component: () => import('@/views/system/AuthRules.vue'), meta: { title: '权限规则' } },
          { path: 'group', name: 'admin-auth-group', component: () => import('@/views/system/AuthGroup.vue'), meta: { title: '权限分组' } },
          { path: 'keys', name: 'admin-api-keys', component: () => import('@/views/system/ApiKeys.vue'), meta: { title: '接口密钥' } },
          // IP 黑白名单已并入 WAF 页，旧地址重定向保留书签兼容
          { path: 'ip-black', redirect: '/admin/security/waf' },
          { path: 'ip-white', redirect: '/admin/security/waf' },
          { path: 'qps', name: 'admin-qps-warn', component: () => import('@/views/system/QpsWarn.vue'), meta: { title: 'QPS 预警' } },
          // 后台页面管理：维护菜单/页面权限点（原在「系统配置」下，与权限规则同属安全域）
          { path: 'pages', name: 'admin-auth-pages', component: () => import('@/views/system/AuthPages.vue'), meta: { title: '后台页面管理' } },
          // 运维增强（均继承安全中心权限，不新增一级菜单）
          { path: 'consistency', name: 'admin-consistency', component: () => import('@/views/system/AuditConsistency.vue'), meta: { title: '一致性审计' } },
          { path: 'audit-queue', name: 'admin-audit-queue', component: () => import('@/views/system/AuditQueue.vue'), meta: { title: '复审工作台' } },
          { path: 'webhooks', name: 'admin-webhooks', component: () => import('@/views/system/Webhooks.vue'), meta: { title: 'Webhook' } },
          { path: 'backup', name: 'admin-backup', component: () => import('@/views/system/Backup.vue'), meta: { title: '备份与迁移' } }
        ]
      },
      // ==================== 查看日志 ====================
      // 系统日志（runtime/ 下的文本日志）+ MCP 调用日志（结构化落库，app/transport/api/controller/mcp-log.go）
      {
        path: 'logs',
        component: () => import('@/views/manage/AdminHub.vue'),
        props: { section: 'logs' },
        meta: { title: '日志' },
        children: [
          { path: '', name: 'admin-logs', component: () => import('@/views/system/Logs.vue'), meta: { title: '查看日志' } },
          { path: 'mcp', name: 'admin-logs-mcp', component: () => import('@/views/system/McpLogs.vue'), meta: { title: 'MCP 调用日志' } }
        ]
      },

      // ==================== 旧地址兼容 ====================
      // 菜单合并（37 → 15）后，老书签 / 站内历史链接仍按原路径访问，这里统一重定向到新位置
      { path: 'placard', redirect: '/admin/content/placard' },
      { path: 'banner', redirect: '/admin/content/banner' },
      { path: 'tags', redirect: '/admin/content/tags' },
      // moments 已升级为独立一级路由，不再需要重定向
      { path: 'certifications', redirect: '/admin/users/certifications' },
      { path: 'cert-types', redirect: '/admin/users/cert-types' },
      { path: 'level', redirect: '/admin/users/level' },
      { path: 'exp', redirect: '/admin/users/exp' },
      { path: 'badges', redirect: '/admin/users/badges' },
      { path: 'integral', redirect: '/admin/goods/integral' },
      { path: 'decoration', redirect: '/admin/goods/decoration' },
      { path: 'checkin', redirect: '/admin/goods/checkin' },
      { path: 'theme', redirect: '/admin/system/theme' },
      // 主题管理已从「系统配置」拆为一级菜单，旧地址兜底
      { path: 'system/themes', redirect: '/admin/themes' },
      { path: 'system/pages', redirect: '/admin/security/pages' },
      { path: 'auth/pages', redirect: '/admin/security/pages' },
      { path: 'auth/rules', redirect: '/admin/security/rules' },
      { path: 'auth/group', redirect: '/admin/security/group' },
      { path: 'api/keys', redirect: '/admin/security/keys' },
      { path: 'ip/black', redirect: '/admin/security/waf' },
      { path: 'ip/white', redirect: '/admin/security/waf' },
      { path: 'qps/warn', redirect: '/admin/security/qps' }
    ]
  },
]
