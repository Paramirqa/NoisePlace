<script setup lang="ts">
withDefaults(defineProps<{
  variant?: 'primary' | 'secondary' | 'ghost' | 'danger'
  type?: 'button' | 'submit' | 'reset'
  disabled?: boolean
  loading?: boolean
  block?: boolean
}>(), {
  variant: 'primary',
  type: 'button',
  disabled: false,
  loading: false,
  block: false,
})
</script>

<template>
  <button
    :type="type"
    class="ui-button"
    :class="[`is-${variant}`, { 'is-block': block }]"
    :disabled="disabled || loading"
    :aria-busy="loading"
  >
    <span v-if="loading" class="button-spinner" aria-hidden="true"></span>
    <slot />
  </button>
</template>

<style scoped>
.ui-button {
  min-height: 40px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 9px;
  padding: 0 16px;
  border: 1px solid transparent;
  border-radius: 8px;
  color: #fff;
  font: inherit;
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
  transition: background .2s, border-color .2s, opacity .2s;
}
.ui-button:disabled { opacity: .55; cursor: not-allowed; }
.is-block { width: 100%; }
.is-primary { background: #8464d7; border-color: #8464d7; }
.is-primary:hover:not(:disabled) { background: #997bf0; }
.is-secondary { background: #211c30; border-color: #403451; color: #eee9f8; }
.is-ghost { background: transparent; border-color: #393244; color: #d8d0e7; }
.is-danger { background: #6f293b; border-color: #8d3c52; }
.button-spinner {
  width: 14px; height: 14px; border: 2px solid #ffffff55;
  border-top-color: white; border-radius: 50%; animation: spin .7s linear infinite;
}
@keyframes spin { to { transform: rotate(360deg); } }
</style>
