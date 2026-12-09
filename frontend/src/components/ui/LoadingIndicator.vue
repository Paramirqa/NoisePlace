<script setup lang="ts">
withDefaults(defineProps<{ label?: string; size?: 'small' | 'medium' | 'large' }>(), {
  label: 'Загрузка...',
  size: 'medium',
})
</script>

<template>
  <div class="loading" role="status" aria-live="polite">
    <span class="spinner" :class="size" aria-hidden="true"></span>
    <span>{{ label }}</span>
  </div>
</template>

<style scoped>
.loading { display: flex; align-items: center; justify-content: center; gap: 11px; color: #aaa2b5; font-size: 13px; }
.spinner { display: inline-block; border: 2px solid #8e79bb55; border-top-color: #b69aff; border-radius: 50%; animation: spin .7s linear infinite; }
.small { width: 14px; height: 14px; }
.medium { width: 22px; height: 22px; }
.large { width: 32px; height: 32px; border-width: 3px; }
@keyframes spin { to { transform: rotate(360deg); } }
</style>
