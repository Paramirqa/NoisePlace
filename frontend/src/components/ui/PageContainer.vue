<template>
  <main class="page-container">
    <slot />
  </main>
</template>

<style scoped>
.page-container { width: min(100%, 1280px); min-height: calc(100vh - 72px); margin: 0 auto; padding: clamp(24px, 4vw, 52px) clamp(16px, 4vw, 48px); }
</style>
