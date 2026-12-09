<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import PageContainer from '@/components/ui/PageContainer.vue'
import UiCard from '@/components/ui/UiCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingIndicator from '@/components/ui/LoadingIndicator.vue'
import UiButton from '@/components/ui/UiButton.vue'
import { catalogApi, type Artist, type Page, type Release } from '@/api/catalog'

const route = useRoute()
const artist = ref<Artist | null>(null)
const releases = ref<Page<Release> | null>(null)
const loading = ref(true)
const error = ref('')
const limit = 20
const page = ref(0)

async function load() {
  loading.value = true
  error.value = ''
  try {
    const id = Number(route.params.id)
    if (!Number.isInteger(id) || id < 1) throw new Error('Некорректный идентификатор исполнителя.')
    const [artistData, releaseData] = await Promise.all([
      catalogApi.getArtist(id),
      catalogApi.getArtistReleases(id, limit, page.value * limit),
    ])
    artist.value = artistData
    releases.value = releaseData
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Не удалось загрузить страницу исполнителя.'
  } finally {
    loading.value = false
  }
}

async function changePage(nextPage: number) {
  if (!releases.value || nextPage < 0 || nextPage * limit >= releases.value.total) return
  page.value = nextPage
  await load()
}

watch(() => route.params.id, load, { immediate: true })
</script>

<template>
  <PageContainer>
    <RouterLink to="/artists" class="back-link">← Все исполнители</RouterLink>
    <LoadingIndicator v-if="loading && !artist" label="Загружаем исполнителя..." size="large" />
    <UiCard v-else-if="error">
      <EmptyState title="Не удалось загрузить исполнителя" :description="error" icon="!">
        <UiButton @click="load">Повторить</UiButton>
      </EmptyState>
    </UiCard>
    <template v-else-if="artist">
      <section class="artist-hero">
        <img v-if="artist.image_url" :src="artist.image_url" :alt="artist.name">
        <div v-else class="hero-placeholder">♫</div>
        <div class="hero-copy"><span class="eyebrow">ARTIST</span><h1>{{ artist.name }}</h1><p v-if="artist.description">{{ artist.description }}</p></div>
      </section>
      <section class="discography">
        <div class="section-heading"><div><span class="eyebrow">DISCOGRAPHY</span><h2>Релизы</h2></div><span v-if="releases">{{ releases.total }} релизов</span></div>
        <LoadingIndicator v-if="loading" label="Загружаем дискографию..." />
        <EmptyState v-else-if="releases && !releases.items.length" title="Релизов пока нет" description="Для этого исполнителя ещё не добавлены релизы." icon="♫" />
        <div v-else-if="releases" class="release-grid">
          <RouterLink v-for="release in releases.items" :key="release.id" :to="{ name: 'release-detail', params: { id: release.id } }" class="release-card">
            <img v-if="release.cover_url" :src="release.cover_url" :alt="release.title" loading="lazy">
            <div v-else class="cover-placeholder">♫</div>
            <div class="release-copy"><h3>{{ release.title }}</h3><span>{{ release.release_type }}<template v-if="release.release_date"> · {{ release.release_date.slice(0, 4) }}</template></span></div>
          </RouterLink>
        </div>
        <nav v-if="releases && releases.total > limit" class="pagination">
          <UiButton variant="secondary" :disabled="page === 0 || loading" @click="changePage(page - 1)">Назад</UiButton>
          <span>{{ page + 1 }} / {{ Math.ceil(releases.total / limit) }}</span>
          <UiButton variant="secondary" :disabled="(page + 1) * limit >= releases.total || loading" @click="changePage(page + 1)">Далее</UiButton>
        </nav>
      </section>
    </template>
  </PageContainer>
</template>

<style scoped>
.back-link { display: inline-block; margin-bottom: 24px; color: #b7a3e8; font-size: 13px; text-decoration: none; }
.artist-hero { display: flex; align-items: center; gap: clamp(22px, 5vw, 48px); margin-bottom: 52px; }
.artist-hero > img, .hero-placeholder { width: clamp(150px, 25vw, 260px); aspect-ratio: 1; flex: 0 0 auto; border-radius: 16px; object-fit: cover; background: #211b2b; }
.hero-placeholder { display: grid; place-items: center; color: #a78aff; font-size: 72px; }
.eyebrow { color: #a78aff; font-size: 10px; font-weight: 800; letter-spacing: 1.8px; }
h1 { margin: 10px 0; color: #f5f3fa; font: 800 clamp(30px, 5vw, 48px) 'Manrope', sans-serif; }
.hero-copy p { max-width: 680px; color: #aaa2b5; font-size: 14px; line-height: 1.8; white-space: pre-line; }
.section-heading { display: flex; justify-content: space-between; align-items: end; margin-bottom: 22px; }
.section-heading h2 { margin: 8px 0 0; color: #f3eff8; font-size: 24px; }
.section-heading > span, .pagination span { color: #928a9e; font-size: 12px; }
.release-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(180px, 1fr)); gap: 18px; }
.release-card { overflow: hidden; border: 1px solid #2d2837; border-radius: 13px; background: #14121a; color: inherit; text-decoration: none; }
.release-card img, .cover-placeholder { display: grid; width: 100%; aspect-ratio: 1; object-fit: cover; background: #211b2b; }
.cover-placeholder { place-items: center; color: #a78aff; font-size: 44px; }
.release-copy { padding: 13px; }
.release-copy h3 { margin: 0 0 6px; color: #f0edf5; font-size: 14px; }
.release-copy span { color: #a49bad; font-size: 11px; text-transform: capitalize; }
.pagination { display: flex; justify-content: center; align-items: center; gap: 18px; margin-top: 26px; }
@media (max-width: 600px) { .artist-hero { align-items: flex-start; flex-direction: column; } }
</style>
