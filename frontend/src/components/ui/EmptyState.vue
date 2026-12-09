<script setup lang="ts">
withDefaults(defineProps<{ title: string; description?: string; icon?: string }>(), {
  description: '',
  icon: '◇',
})
</script>

<template>
  <section class="empty-state">
    <div class="empty-icon" aria-hidden="true">{{ icon }}</div>
    <h2>{{ title }}</h2>
    <p v-if="description">{{ description }}</p>
    <div v-if="$slots.default" class="empty-actions"><slot /></div>
  </section>
</template>

<style scoped>
.empty-state { display: grid; justify-items: center; gap: 10px; padding: clamp(28px, 6vw, 56px) 20px; border: 1px dashed #40374d; border-radius: 14px; background: #14121a; text-align: center; }
.empty-icon { color: #a78aff; font-size: 30px; }
h2 { margin: 0; color: #f0edf5; font-size: 18px; }
p { max-width: 440px; margin: 0; color: #96909f; font-size: 13px; line-height: 1.6; }
.empty-actions { margin-top: 8px; }
</style>
