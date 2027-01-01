import { createRouter, createWebHistory } from 'vue-router'
import { openAuth } from '@/auth/useAuth'
import { progressStart, progressDone } from '@/utils/progress'
import { applyRouteTitle } from '@/utils/pageTitle'
import { closeLightbox } from '@/utils/lightbox'

const routes = [
  // /install 由 admin 系统产物提供，前台主题不再注册该路由。
  // 文档站：独立布局（独立侧边栏 + 独立内容区，与 /user 同级）
  // 必须放在 `/` 之前：MainLayout 下最后有 `:key` 兜底路由，否则 /docs 会被它吞掉
  //路径规则：/docs 为项目列表，/docs/:项目 为项目概览，/docs/:项目/:目录/:页面 为正文
    {
      path: '/docs',
      component: () => import('@/views/content/docs/Layout.vue'),
      meta: { title: '文档' },
      children: [
        { path: '', name: 'docs', component: () => import('@/views/content/docs/Projects.vue') },
        {
          path: ':version',
          name: 'docs-version',
          component: () => import('@/views/content/docs/Home.vue'),
          props: true
        },
      {
        path: ':version/:group/:slug',
        name: 'docs-detail',
        component: () => import('@/views/content/docs/Page.vue'),
        props: true
      }
    ]
  },
  // 消息中心：私信 + 群聊共用一份左栏列表（/chat）
  // 右栏是子路由：/chat/:uid 私信，/chat/room/:id 群聊；/chat 无选中时显示空态。
  // 窄屏下变成单栏（有选中只看聊天，没有只看列表）。
  //
  // 游客可进：列表里只展示公共大厅，群聊页只读（输入框换成「请登录」提示）。
  // 只读接口 room/list、room/info、room/messages 是 type=common（见 app/model/auth-rules.go），
  // 私信子路由 /chat/:uid 仍然要登录。
  {
    path: '/chat',
    component: () => import('@/views/community/chat/Layout.vue'),
    meta: { title: '消息' },
    children: [
      {
        path: 'room/:id(\\d+)',
        name: 'room',
        component: () => import('@/views/community/room/Index.vue'),
        meta: { title: '群聊' }
      },
      // 发现群聊已改为消息页的弹窗（Layout 的罗盘按钮），旧地址回消息列表
      { path: 'discover', redirect: '/chat' },
      {
        // 私信不强制登录：游客直接访问 /chat/2 时，页面里显示「登录后即可查看私信」
        // 的引导（去登录 / 先进公共大厅），而不是被守卫一把甩到登录页
        path: ':uid(\\d+)',
        name: 'chat-dm',
        component: () => import('@/views/community/messages/Index.vue'),
        meta: { title: '私信' }
      }
    ]
  },
  // 群邀请落地页：链接与二维码都指向 /join/<code>
  // 未登录由守卫带到登录页，登录后带 redirect 回到这里
  {
    path: '/join/:code([A-Za-z0-9]+)',
    name: 'room-join',
    component: () => import('@/views/community/room/Join.vue'),
    meta: { auth: true, title: '加入群聊' }
  },
  // 旧地址兼容：/messages?to=1、/room/1、/room 都跳到 /chat 下的对应页面
  {
    path: '/messages',
    redirect: (to) => (to.query.to ? `/chat/${to.query.to}` : '/chat')
  },
  {
    path: '/room',
    redirect: '/chat'
  },
  {
    path: '/room/:id(\\d+)',
    redirect: (to) => `/chat/room/${to.params.id}`
  },
  {
    path: '/',
    component: () => import('@/layouts/MainLayout.vue'),
    children: [
      { path: '', name: 'home', component: () => import('@/views/content/home/Index.vue'), meta: { title: '首页' } },
      { path: 'articles', name: 'articles', component: () => import('@/views/content/article/List.vue'), meta: { title: '文章' } },
      { path: 'archives/:id', name: 'article-detail', component: () => import('@/views/content/article/Detail.vue'), meta: { title: '文章' } },
      { path: 'archives', name: 'archives', component: () => import('@/views/content/article/Archives.vue'), meta: { title: '归档' } },
      // 独立的话题云页已并入话题广场（/topics：热度榜 + 搜索 + 我关注的，侧栏的「话题广场」入口也指向它）
      // 旧地址保留重定向，避免老书签 / 站内自定义导航链接失效
      { path: 'tags', name: 'tags', redirect: '/topics' },
      // 话题（Hashtag）：广场 + 聚合页
      // 旧的 /tag/:key 统一重定向到话题页（话题页同时含动态与文章，是话题页的超集）
      { path: 'topics', name: 'topics', component: () => import('@/views/content/topic/Index.vue'), meta: { title: '话题广场' } },
      { path: 'topic/:key', name: 'topic', component: () => import('@/views/content/topic/Detail.vue'), props: true, meta: { title: '话题' } },
      { path: 'tag/:key', name: 'tag', redirect: (to) => ({ path: `/topic/${to.params.key}` }) },
      { path: 'categories', name: 'categories', component: () => import('@/views/content/article/CategoryList.vue'), meta: { title: '文章分类' } },
      // 二级分类：/category/父key/子key（必须在单段 :key 之前，否则会被单段路由吃掉）
      { path: 'category/:parent/:key', name: 'category-child', component: () => import('@/views/content/article/CategoryDetail.vue'), props: true, meta: { title: '文章分类' } },
      // 单段兼容：顶层分类 /category/key，以及旧链接 /category/riji
      { path: 'category/:key', name: 'category', component: () => import('@/views/content/article/CategoryDetail.vue'), props: true, meta: { title: '文章分类' } },
      // 动态列表页已下线（views/content/moments 只保留详情页）：列表场景由首页「发现」与 /feed 聚合流承担。
      // 旧地址 /moments 原本是「发动态」页，所以重定向到首页并带 compose=1，落地直接打开发布弹窗
      // （首页 onMounted / watch 处理，见 views/content/home/Index.vue 的 openComposeFromQuery）
      { path: 'moments', name: 'moments', redirect: { name: 'home', query: { compose: '1' } } },
      { path: 'moments/:id', name: 'moment-detail', component: () => import('@/views/content/moments/Detail.vue'), props: true, meta: { title: '动态详情' } },
      // 聚合流（关注 / 推荐 / 热门）：按关注关系算的个性化数据，必须登录
      // （后端 feed 接口同样是 path=all&type=login，见 app/model/auth-rules.go）
      { path: 'feed', name: 'feed', component: () => import('@/views/content/feed/Index.vue'), meta: { auth: true, title: '发现' } },
      { path: 'links', name: 'links', component: () => import('@/views/content/links/Index.vue'), meta: { title: '友情链接' } },
      // 搜索 / 签到：原先是弹窗，现改为独立页面（支持 /search?q=xxx&scope=article 直达）
      { path: 'search', name: 'search', component: () => import('@/views/content/Search.vue'), meta: { title: '搜索' } },
      { path: 'checkin', name: 'checkin', component: () => import('@/views/account/Checkin.vue'), meta: { title: '每日签到' } },
      // 消息通知：从用户中心独立出来，不再套 /user 的侧边导航，改为挂在 MainLayout 下
      // —— 这样站点的顶部导航与手机底部 Tab Bar 都会正常显示。
      // 旧地址 /user/notifications 保留重定向。
      {
        path: 'notifications',
        name: 'notifications',
        component: () => import('@/views/community/notifications/Index.vue'),
        meta: { auth: true, title: '消息通知' }
      },
      // 勋章馆 / 佩戴榜：公开的荣誉墙（按稀有度分组，带持有人数与正在佩戴的用户）
      { path: 'badges', name: 'badges', component: () => import('@/views/community/badge/Index.vue'), meta: { title: '勋章馆' } },
      { path: 'goods', name: 'goods', component: () => import('@/views/account/goods/Index.vue'), meta: { title: '积分商城' } },
      { path: 'about', name: 'about', component: () => import('@/views/content/page/Index.vue'), props: { pageKey: 'about' }, meta: { title: '关于' } },
      // 用户协议 / 隐私协议：内容取自站点配置 Mellow_functions.auth_dialog_agreement
      // （与登录弹窗里的协议弹窗同一份内容；必须注册在下面的 /:key 兜底路由之前）
      {
        path: 'agreement',
        name: 'agreement',
        component: () => import('@/views/system/Agreement.vue'),
        props: { type: 'user' },
        // 标签标题会显示成「用户协议 - 站点名」（与页面 H1 一致）
        meta: { title: '用户协议' }
      },
      {
        path: 'privacy',
        name: 'privacy',
        component: () => import('@/views/system/Agreement.vue'),
        props: { type: 'privacy' },
        meta: { title: '隐私协议' }
      },
      // 社区成员列表 /members（必须在 /:key 兜底之前）
      { path: 'members', name: 'members', component: () => import('@/views/community/member/Index.vue'), meta: { title: '社区成员' } },
      // 用户主页 /author/:id（必须在 /:key 之前，避免被兜底路由拦截）
      { path: 'author/:id', name: 'author', component: () => import('@/views/account/user/Author.vue'), props: true, meta: { title: '用户主页' } },
      // 独立页面 /page/:id：按 id 直达（作者页 / 评论通知 / 打赏通知都用 id 形式）
      { path: 'page/:id', name: 'page-detail', component: () => import('@/views/content/page/Index.vue'), props: true, meta: { title: '页面' } },
      // 独立页面 /:key（必须放在最后，避免与其他固定路径冲突）
      { path: ':key', name: 'page', component: () => import('@/views/content/page/Index.vue'), props: (route) => ({ pageKey: route.params.key }), meta: { title: '页面' } },
    ]
  },
  // 用户中心：与 /admin 一样是独立于前台 MainLayout 的顶级路由，拥有自己的完整布局
  {
    path: '/user',
    component: () => import('@/views/account/user/Layout.vue'),
    meta: { auth: true },
    children: [
      // 「我的」聚合页：手机端底栏「我的」的落地页（导航入口 + 信息展示，不承载具体的设置表单）
    { path: '', name: 'user-home', component: () => import('@/views/account/user/Index.vue'), meta: { title: '我的' } },
      { path: 'profile', name: 'user-profile', component: () => import('@/views/account/user/Profile.vue'), meta: { title: '个人资料' } },
      { path: 'settings', name: 'user-settings', component: () => import('@/views/account/user/Settings.vue'), meta: { title: '隐私设置' } },
      // 「联系方式」页已下线：邮箱 / 手机号改绑并入「账号安全」，个人网站设置并入「个人资料」；
      // 旧地址保留为重定向，避免书签 / 外部链接 404
      { path: 'contact', name: 'user-contact', redirect: '/user/profile' },
      { path: 'security', name: 'user-security', component: () => import('@/views/account/user/Security.vue'), meta: { title: '账号安全' } },
      { path: 'exp', name: 'user-exp', component: () => import('@/views/account/user/Exp.vue'), meta: { title: '等级经验' } },
      { path: 'integral', name: 'user-integral', component: () => import('@/views/account/user/Integral.vue'), meta: { title: '我的积分' } },
      // 我的装扮：查看/佩戴已拥有的头像框与头衔（商城只负责兑换，管理集中在这里）
      { path: 'decorations', name: 'user-decorations', component: () => import('@/views/account/user/Decorations.vue'), meta: { title: '我的装扮' } },
      // 我的勋章：已获得的勋章 + 未完成的任务条件与进度
      { path: 'badges', name: 'user-badges', component: () => import('@/views/account/user/Badges.vue'), meta: { title: '我的勋章' } },
      // 我的认证：按后台配置的认证类型提交申请、查看审核进度与已通过的认证信息
      { path: 'verification', name: 'user-verification', component: () => import('@/views/account/user/Verification.vue'), meta: { title: '我的认证' } },
      // 我的附件：查看并管理自己上传的附件（预览 / 重命名 / 删除）
      { path: 'attachments', name: 'user-attachments', component: () => import('@/views/account/user/Attachments.vue'), meta: { title: '我的附件' } },
      // 消息通知已独立为 /notifications（挂在站点布局下，不带用户中心侧栏），旧地址保留重定向
      { path: 'notifications', redirect: '/notifications' },
      // 消息已合并为 /chat：旧地址保留重定向，
      // 书签、站内旧链接、?to=<uid> 直达参数都不会失效
      {
        path: 'messages',
        redirect: (to) => (to.query.to ? `/chat/${to.query.to}` : '/chat')
      },
      // 拉黑与举报：我的拉黑列表（可解除）+ 我提交的举报与处理进展（可撤回）
      { path: 'blocks', name: 'user-blocks', component: () => import('@/views/account/user/Blocks.vue'), meta: { title: '拉黑与举报' } },
      // 站点配置（管理员）：已迁至后台 /admin/system 的「网站设置」模块，旧地址保留为重定向
      {
        path: 'site',
        name: 'user-site',
        redirect: { path: '/admin/system', query: { tab: 'site' } },
        meta: { auth: true }
      }
    ]
  },
  // 创作中心：与 /admin 一样是独立于前台 MainLayout 的顶级路由，拥有自己的完整布局
  {
    path: '/manage',
    component: () => import('@/views/manage/Layout.vue'),
    meta: { auth: true },
    children: [
      { path: '', name: 'manage', component: () => import('@/views/manage/Index.vue'), meta: { title: '创作中心' } },
      { path: 'moments', name: 'manage-moments', component: () => import('@/views/manage/Moments.vue'), meta: { title: '动态管理' } },
      { path: 'posts', name: 'manage-posts', component: () => import('@/views/manage/Posts.vue'), meta: { title: '我的文章' } },
      { path: 'posts/write', name: 'manage-post-write', component: () => import('@/views/manage/PostWrite.vue'), meta: { title: '写文章' } },
      { path: 'posts/edit/:id', name: 'manage-post-edit', component: () => import('@/views/manage/PostWrite.vue'), meta: { title: '编辑文章' } },
      { path: 'links', name: 'manage-links', component: () => import('@/views/manage/Links.vue'), meta: { title: '友链管理' } },
      // 站点功能设置（侧边栏 / 悬浮按钮）：已内置在 Mellow，不再依赖后台主题设置
      { path: 'functions', name: 'manage-functions', component: () => import('@/views/system/functions.vue'), meta: { title: '站点功能设置' } }
    ]
  },
  // 认证统一使用 <AuthDialog /> 弹窗；/auth/* 是 admin 提供的系统页，
  // 前台主题不再注册同名路由，也不渲染独立认证页面。
  // 小黑屋（封禁公示）：独立于前台 MainLayout 的顶级路由，页面自己撑满视口，
  // 不带左右栏 / 顶栏 / 页脚等任何布局与导航组件（与 /404 同级，路径仍是 /blackroom）
  { path: '/blackroom', name: 'blackroom', component: () => import('@/views/system/Blackroom.vue'), meta: { title: '小黑屋' } },
  // 统一回调域回跳后的登录完成页：兑换一次性票据并写入本地登录态
  { path: '/auth/oauth/finish', name: 'oauth-finish', component: () => import('@/views/account/auth/OAuthFinish.vue'), meta: { title: '登录完成' } },
  { path: '/:pathMatch(.*)*', name: 'not-found', component: () => import('@/views/system/NotFound.vue'), meta: { title: '页面不存在' } }
]

const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior(_to, _from, saved) {
    if (saved) return saved
    return { top: 0 }
  }
})

router.beforeEach((to) => {
  // 后台由独立应用托管（/admin）：站内任何指向 /admin 的跳转都整页交给浏览器。
  // 走前台路由会命中 catch-all 显示「页面不存在」，还要手动刷新才能进后台。
  if (to.path === '/admin' || to.path.startsWith('/admin/')) {
    window.location.assign(to.fullPath)
    return false
  }

  progressStart()

  // 需要登录：本地没有登录态就打开主题认证弹窗（后端仍会再校验 token）
  if (to.matched.some((r) => r.meta?.auth)) {
    const userStr = localStorage.getItem('blog_user')
    if (!userStr || userStr === 'null') {
      // 前台认证统一用弹窗；取消当前导航，避免再去找不存在的 login 路由
      openAuth('login', { redirect: to.fullPath })
      return false
    }
  }

  return true
})

router.afterEach((to) => {
  progressDone()
  // 浏览器标签标题：meta.title（后台各页已用它作为页面名）- 站点名
  // 每次切换路由都会重算，因此不会出现「停在上一页标题」的情况，见 utils/pageTitle.js
  applyRouteTitle(to)
  // 灯箱是全局单例状态（utils/lightbox），跨布局切换时可能残留：
  // 例如在后台点了轮播图 / 举报证据图，当时没有灯箱组件接管，状态一直停在 visible，
  // 切回前台布局后就会「凭空」弹出来。这里每次路由切换都强制关闭。
  closeLightbox()
})

export default router