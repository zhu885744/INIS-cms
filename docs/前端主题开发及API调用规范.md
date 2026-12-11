# 前端主题开发及 API 调用规范

## 一、前端主题开发规范

后台管理端（`/admin`）已从主题中拆出、独立构建（`Mellow/admin.html` + `Mellow/src/admin`），
主题只负责前台页面与 `/install` 安装向导；开发主题时不要引用 `views/admin` 或后台路由。

分类、标签、文章等路径规范
/archives/:id    文章详情
/:key            独立页面
/category/:key   分类详情
/tag/:key        标签详情


表情包渲染规范
/api/attachment/emoji   后端提供的表情包列表api
需要按照下面规范，后端才能渲染表情
[emoji:表情链接]