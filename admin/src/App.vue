<template>
  <RouterView />
  <!-- 全局图片灯箱：后台的轮播图、举报证据、评论图片等都要能预览 -->
  <Lightbox />
  <!-- 滑块验证：后台登录/发送验证码被判定频繁时由 request.js 唤起 -->
  <SliderCaptcha />
  <!-- 后台会话（scope=admin）失效时唤起「重新验证密码」 -->
  <AdminUnlockDialog />
</template>

<script setup>
import { watch } from 'vue'
import { RouterView } from 'vue-router'
import { useSiteStore } from '@/shared/stores/site'
import { applySiteAssets } from '@/shared/utils/siteAssets'
import SliderCaptcha from '@/shared/components/SliderCaptcha.vue'
import AdminUnlockDialog from '@/components/AdminUnlockDialog.vue'
import Lightbox from '@/shared/components/Lightbox.vue'

// 后台也需要站点名称 / 图标等基础信息（侧栏标题、浏览器标签）
const siteStore = useSiteStore()

watch(
  () => siteStore.config,
  (config) => applySiteAssets(config || {}),
  { immediate: true, deep: true }
)

siteStore.load()
</script>
