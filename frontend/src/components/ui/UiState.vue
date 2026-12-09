<script setup lang="ts">
withDefaults(defineProps<{
  type?: 'error' | 'success' | 'info'
  title?: string
}>(), { type: 'info' })
</script>

<template>
  <div class="ui-state" :class="`is-${type}`" :role="type === 'error' ? 'alert' : 'status'">
    <strong v-if="title">{{ title }}</strong>
    <div><slot /></div>
  </div>
</template>

<style scoped>
.ui-state { padding: 13px 15px; border: 1px solid #393244; border-radius: 9px; background: #17141e; color: #c9c1d5; font-size: 13px; line-height: 1.55; }
strong { display: block; margin-bottom: 4px; }
.is-error { border-color: #713849; background: #2a1720; color: #ff9bab; }
.is-success { border-color: #315d4a; background: #15271f; color: #9de0ba; }
.is-info { border-color: #403451; background: #211c30; }
</style>
