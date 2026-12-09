<script setup lang="ts">
import PageContainer from '@/components/ui/PageContainer.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
</script>

<template>
  <PageContainer>
    <EmptyState
      title="Страница не найдена"
      description="Возможно, ссылка устарела или адрес был введён с ошибкой."
      icon="404"
    >
      <RouterLink class="home-link" to="/">Вернуться на главную</RouterLink>
    </EmptyState>
  </PageContainer>
</template>

<style scoped>
.home-link { display: inline-flex; padding: 10px 15px; border-radius: 8px; color: white; background: #8464d7; text-decoration: none; font-size: 12px; font-weight: 700; }
</style>
