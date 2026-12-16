<template>
  <div class="empty">
    <div class="empty-icon">
      <i v-if="icon.startsWith('bi ')" :class="icon" />
      <template v-else>{{ icon }}</template>
    </div>
    <div class="empty-text">{{ text }}</div>
    <div v-if="$slots.default || actionText" class="empty-action">
      <slot>
        <button v-if="actionText" type="button" class="btn btn-primary btn-sm" @click="$emit('action')">
          {{ actionText }}
        </button>
      </slot>
    </div>
  </div>
</template>

<script setup>
defineProps({
  icon: { type: String, default: '∅' },
  text: { type: String, default: '暂无数据' },
  // 操作引导：传了就渲染一个主按钮；也可用默认插槽放更丰富的操作
  actionText: { type: String, default: '' }
})

defineEmits(['action'])
</script>

<style scoped>
.empty {
  padding: 64px 16px;
  text-align: center;
  color: var(--text-muted);
  font-size: 13px;
}
.empty-icon {
  font-size: 48px;
  font-family: serif;
  margin-bottom: 8px;
  opacity: 0.4;
}
.empty-icon i {
  font-family: inherit;
}
.empty-text {
  font-size: 13px;
}
.empty-action {
  margin-top: 16px;
}
</style>