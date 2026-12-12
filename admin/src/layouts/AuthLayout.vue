<template>
  <div class="admin-auth">
    <main class="admin-auth-main">
      <section class="admin-auth-card">
        <router-view />
      </section>
      <p class="admin-auth-tip">统一账号体系 · 前台与后台使用同一入口</p>
    </main>
  </div>
</template>

<script setup>
/**
 * 系统认证页布局（admin 专用）
 *
 * 刻意与前台主题的认证页区分：无渐变背景、无衬线标题、卡片只保留细边框，
 * 走后台管理端的简约风格；这里不加载站点配置，避免认证页依赖主题产物。
 */
</script>

<style scoped>
.admin-auth {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--bg-soft, #f7f8fa);
  color: var(--text);
}
.admin-auth-main {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 32px 16px 48px;
}
.admin-auth-card {
  width: 100%;
  max-width: 380px;
  padding: 28px 26px 26px;
  border: 1px solid var(--border-soft);
  border-radius: 8px;
  background: var(--bg-card);
  box-shadow: 0 2px 10px rgba(0, 0, 0, 0.03);
}
.admin-auth-tip {
  margin: 0;
  font-size: 11px;
  color: var(--text-light, var(--text-muted));
}
@media (max-width: 480px) {
  .admin-auth-card {
    padding: 22px 18px;
  }
}
</style>
