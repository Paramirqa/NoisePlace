<script setup lang="ts">
defineProps<{
  modelValue: string
  label: string
  id: string
  type?: string
  placeholder?: string
  autocomplete?: string
  required?: boolean
  disabled?: boolean
  error?: string
}>()
defineEmits<{ 'update:modelValue': [value: string] }>()
</script>

<template>
  <div class="field">
    <label :for="id">{{ label }}</label>
    <input
      :id="id"
      :type="type || 'text'"
      :value="modelValue"
      :placeholder="placeholder"
      :autocomplete="autocomplete"
      :required="required"
      :disabled="disabled"
      :aria-invalid="Boolean(error)"
      :aria-describedby="error ? `${id}-error` : undefined"
      @input="$emit('update:modelValue', ($event.target as HTMLInputElement).value)"
    />
    <p v-if="error" :id="`${id}-error`" class="field-error" role="alert">{{ error }}</p>
  </div>
</template>

<style scoped>
.field { display: grid; gap: 8px; min-width: 0; }
label { color: #d9d2e5; font-size: 13px; }
input {
  width: 100%; min-width: 0; box-sizing: border-box; padding: 13px 14px;
  border: 1px solid #393047; border-radius: 9px; outline: none;
  color: #fff; background: #100e18; font: inherit; font-size: 14px;
}
input:focus { border-color: #a879ff; box-shadow: 0 0 0 3px #a879ff1f; }
input:disabled { opacity: .6; cursor: not-allowed; }
input[aria-invalid="true"] { border-color: #df6478; }
.field-error { margin: 0; color: #ff8293; font-size: 12px; }
</style>
