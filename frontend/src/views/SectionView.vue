<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import PageContainer from '@/components/ui/PageContainer.vue'
import UiCard from '@/components/ui/UiCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'

const route = useRoute()
const title = computed(() => String(route.meta.title ?? 'Раздел'))
const description = computed(() => String(route.meta.description ?? ''))
const query = computed(() => typeof route.query.q === 'string' ? route.query.q : '')
const isLibrary = computed(() => route.name === 'library')
</script>

<template>
  <PageContainer>
    <div class="page-heading">
      <div>
        <span class="eyebrow">NOISEPLACE / EXPLORE</span>
        <h1>{{ title }}</h1>
        <p>{{ description }}</p>
      </div>
    </div>

    <UiCard>
      <EmptyState
        :title="isLibrary ? 'Библиотека пока пуста' : query ? `По запросу «${query}» ничего не найдено` : 'Раздел готовится к запуску'"
        :description="isLibrary ? 'Сохраняй понравившиеся релизы — они появятся здесь.' : 'Здесь появится каталог с данными из NoisePlace.'"
        :icon="isLibrary ? '♡' : '♫'"
      >
        <RouterLink v-if="isLibrary" to="/releases" class="action-link">Перейти к релизам</RouterLink>
        <RouterLink v-else to="/" class="action-link">На главную</RouterLink>
      </EmptyState>
    </UiCard>
  </PageContainer>
</template>

<style scoped>
.page-heading { display: flex; align-items: end; justify-content: space-between; margin-bottom: 28px; }
.eyebrow { color: #a78aff; font-size: 10px; font-weight: 800; letter-spacing: 1.8px; }
h1 { margin: 10px 0; color: #f5f3fa; font: 800 clamp(30px, 5vw, 44px) 'Manrope', sans-serif; letter-spacing: -1.5px; }
.page-heading p { max-width: 620px; margin: 0; color: #9b95a5; font-size: 14px; line-height: 1.7; }
.action-link { display: inline-flex; padding: 10px 15px; border-radius: 8px; color: white; background: #8464d7; text-decoration: none; font-size: 12px; font-weight: 700; }
</style>
