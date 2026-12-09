<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import PageContainer from '@/components/ui/PageContainer.vue'
import UiCard from '@/components/ui/UiCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingIndicator from '@/components/ui/LoadingIndicator.vue'
import UiButton from '@/components/ui/UiButton.vue'
import { catalogApi, type Release } from '@/api/catalog'

const route = useRoute()
const release = ref<Release | null>(null)
const loading = ref(true)
const error = ref('')

async function load() {
  loading.value = true
  error.value = ''
  try {
    const id = Number(route.params.id)
    if (!Number.isInteger(id) || id < 1) throw new Error('Некорректный идентификатор релиза.')
    release.value = await catalogApi.getRelease(id)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Не удалось загрузить релиз.'
  } finally {
    loading.value = false
  }
}

watch(() => route.params.id, load, { immediate: true })
</script>

<template>
  <PageContainer>
    <RouterLink to="/releases" class="back-link">← Все релизы</RouterLink>
    <LoadingIndicator v-if="loading" label="Загружаем релиз..." size="large" />
    <UiCard v-else-if="error">
      <EmptyState title="Не удалось загрузить релиз" :description="error" icon="!">
        <UiButton @click="load">Повторить</UiButton>
      </EmptyState>
    </UiCard>
    <section v-else-if="release" class="release-detail">
      <img v-if="release.cover_url" class="cover" :src="release.cover_url" :alt="release.title">
      <div v-else class="cover cover-placeholder">♫</div>
      <div class="release-info">
        <span class="eyebrow">RELEASE</span>
        <h1>{{ release.title }}</h1>
        <p class="metadata">{{ release.release_type }}<template v-if="release.release_date"> · {{ release.release_date }}</template></p>
        <p v-if="release.description" class="description">{{ release.description }}</p>
        <section class="artists">
          <h2>Исполнители</h2>
          <EmptyState v-if="!release.artists?.length" title="Исполнители не указаны" icon="♫" />
          <ul v-else>
            <li v-for="artist in release.artists" :key="`${artist.id}-${artist.role}`">
              <RouterLink :to="{ name: 'artist-detail', params: { id: artist.id } }">{{ artist.name }}</RouterLink>
              <span>{{ artist.role }}</span>
            </li>
          </ul>
        </section>
      </div>
    </section>
  </PageContainer>
</template>

<style scoped>
.back-link { display: inline-block; margin-bottom: 24px; color: #b7a3e8; font-size: 13px; text-decoration: none; }
.release-detail { display: grid; grid-template-columns: minmax(220px, 360px) minmax(0, 1fr); align-items: start; gap: clamp(26px, 5vw, 56px); }
.cover { display: block; width: 100%; aspect-ratio: 1; border-radius: 16px; object-fit: cover; background: #211b2b; }
.cover-placeholder { display: grid; place-items: center; color: #a78aff; font-size: 90px; }
.eyebrow { color: #a78aff; font-size: 10px; font-weight: 800; letter-spacing: 1.8px; }
h1 { margin: 10px 0; color: #f5f3fa; font: 800 clamp(30px, 5vw, 46px) 'Manrope', sans-serif; }
.metadata { color: #a49bad; font-size: 13px; text-transform: capitalize; }
.description { margin: 24px 0; color: #b2abba; font-size: 14px; line-height: 1.8; white-space: pre-line; }
.artists { margin-top: 30px; }
.artists h2 { color: #f0edf5; font-size: 17px; }
.artists ul { display: grid; gap: 10px; margin: 0; padding: 0; list-style: none; }
.artists li { display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 12px 14px; border: 1px solid #302a3a; border-radius: 9px; background: #14121a; }
.artists a { color: #e8defc; font-size: 13px; text-decoration: none; }
.artists a:hover { color: #b99aff; }
.artists li > span { color: #938a9f; font-size: 11px; text-transform: capitalize; }
@media (max-width: 680px) { .release-detail { grid-template-columns: 1fr; } .cover { max-width: 320px; } }
</style>
