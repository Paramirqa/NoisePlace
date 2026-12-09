<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'

const props = defineProps<{ modelValue: boolean; title: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()

function close() { emit('update:modelValue', false) }
function onKeydown(event: KeyboardEvent) { if (event.key === 'Escape' && props.modelValue) close() }
onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Teleport to="body">
    <div v-if="modelValue" class="modal-backdrop" @click.self="close">
      <section class="modal" role="dialog" aria-modal="true" :aria-label="title">
        <header><h2>{{ title }}</h2><button type="button" aria-label="Закрыть" @click="close">×</button></header>
        <div class="modal-content"><slot /></div>
        <footer v-if="$slots.footer"><slot name="footer" /></footer>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.modal-backdrop { position: fixed; inset: 0; z-index: 1000; display: grid; place-items: center; padding: 20px; background: #050409c9; }
.modal { width: min(100%, 520px); max-height: min(85vh, 760px); overflow: auto; border: 1px solid #46375b; border-radius: 16px; background: #191620; color: #f5f3fa; box-shadow: 0 24px 90px #0008; }
header, footer { display: flex; align-items: center; justify-content: space-between; gap: 16px; padding: 18px 22px; border-bottom: 1px solid #302a3a; }
header h2 { margin: 0; font-size: 17px; }
header button { border: 0; background: transparent; color: #d7cbea; font-size: 25px; cursor: pointer; }
.modal-content { padding: 22px; }
footer { border-top: 1px solid #302a3a; border-bottom: 0; }
</style>
