<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import PageContainer from '@/components/ui/PageContainer.vue'
import UiCard from '@/components/ui/UiCard.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import LoadingIndicator from '@/components/ui/LoadingIndicator.vue'
import UiButton from '@/components/ui/UiButton.vue'
import { catalogApi, type Artist, type Page, type Release } from '@/api/catalog'

const route = useRoute()
const isArtists = computed(() => route.name === 'artists')
const title = computed(() => isArtists.value ? 'Исполнители' : 'Релизы')
const description = computed(() => isArtists.value
  ? 'Открывай новых артистов и знакомься с их музыкой.'
  : 'Исследуй альбомы, EP и синглы.')
const search = ref('')
const page = ref(0)
const limit = 20
const data = ref<Page<Artist> | Page<Release> | null>(null)
const loading = ref(false)
const error = ref('')
let debounceTimer: ReturnType<typeof setTimeout> | undefined
let requestId = 0

const artists = computed(() => (data.value?.items ?? []) as Artist[])
const releases = computed(() => (data.value?.items ?? []) as Release[])
const totalPages = computed(() => Math.ceil((data.value?.total ?? 0) / limit))
const currentPage = computed(() => Math.floor((data.value?.offset ?? 0) / limit) + 1)

async function load() {
  const currentRequest = ++requestId
  loading.value = true
  error.value = ''
  try {
    const offset = page.value * limit
    data.value = isArtists.value
      ? await catalogApi.getArtists(search.value, limit, offset)
      : await catalogApi.getReleases(search.value, limit, offset)
  } catch (cause) {
    if (currentRequest === requestId) error.value = cause instanceof Error ? cause.message : 'Не удалось загрузить каталог.'
  } finally {
    if (currentRequest === requestId) loading.value = false
  }
}

function changePage(nextPage: number) {
  if (nextPage < 0 || nextPage >= totalPages.value || loading.value) return
  page.value = nextPage
  void load()
}

watch(search, () => {
  if (debounceTimer) clearTimeout(debounceTimer)
  page.value = 0
  debounceTimer = setTimeout(() => void load(), 350)
})

watch(isArtists, () => {
  if (debounceTimer) clearTimeout(debounceTimer)
  search.value = ''
  page.value = 0
  void load()
}, { immediate: true })

onBeforeUnmount(() => {
  if (debounceTimer) clearTimeout(debounceTimer)
  requestId++
})
</script>

<template>
  <PageContainer>
    <header class="page-heading">
      <div>
        <span class="eyebrow">NOISEPLACE / EXPLORE</span>
        <h1>{{ title }}</h1>
        <p>{{ description }}</p>
      </div>
    </header>

    <div class="catalog-toolbar">
      <label class="search-field">
        <span aria-hidden="true">⌕</span>
        <input v-model="search" type="search" :placeholder="isArtists ? 'Найти исполнителя...' : 'Найти релиз...'" :aria-label="isArtists ? 'Поиск исполнителей' : 'Поиск релизов'">
      </label>
      <span class="results-count" v-if="data && !loading">{{ data.total }} {{ isArtists ? 'исполнителей' : 'релизов' }}</span>
    </div>

    <LoadingIndicator v-if="loading && !data" label="Загружаем каталог..." size="large" />
    <UiCard v-else-if="error">
      <EmptyState title="Не удалось загрузить каталог" :description="error" icon="!">
        <UiButton @click="load">Повторить</UiButton>
      </EmptyState>
    </UiCard>
    <UiCard v-else-if="data && data.items.length === 0">
      <EmptyState :title="search ? 'Ничего не найдено' : 'Каталог пока пуст'" :description="search ? 'Попробуй изменить поисковый запрос.' : 'В каталоге пока нет записей.'" icon="⌕" />
    </UiCard>

    <div v-else-if="data" class="catalog-content" :aria-busy="loading">
      <div v-if="loading" class="refresh-indicator"><LoadingIndicator label="Обновляем результаты..." size="small" /></div>
      <div v-if="isArtists" class="artist-grid">
        <RouterLink v-for="artist in artists" :key="artist.id" :to="{ name: 'artist-detail', params: { id: artist.id } }" class="artist-card">
          <img v-if="artist.image_url" :src="artist.image_url" :alt="artist.name" loading="lazy">
          <div v-else class="image-placeholder">♫</div>
          <div class="card-copy"><h2>{{ artist.name }}</h2><span>Исполнитель <span aria-hidden="true">↗</span></span></div>
        </RouterLink>
      </div>
      <div v-else class="release-grid">
        <RouterLink v-for="release in releases" :key="release.id" :to="{ name: 'release-detail', params: { id: release.id } }" class="release-card">
          <img v-if="release.cover_url" :src="release.cover_url" :alt="release.title" loading="lazy">
          <div v-else class="image-placeholder">♫</div>
          <div class="card-copy">
            <h2>{{ release.title }}</h2>
            <span>{{ release.release_type }}<template v-if="release.release_date"> · {{ release.release_date.slice(0, 4) }}</template></span>
            <p v-if="release.artists?.length">{{ release.artists.map(artist => artist.name).join(', ') }}</p>
          </div>
        </RouterLink>
      </div>

      <nav v-if="totalPages > 1" class="pagination" aria-label="Страницы каталога">
        <UiButton variant="secondary" :disabled="page === 0 || loading" @click="changePage(page - 1)">Назад</UiButton>
        <span>Страница {{ currentPage }} из {{ totalPages }}</span>
        <UiButton variant="secondary" :disabled="page + 1 >= totalPages || loading" @click="changePage(page + 1)">Далее</UiButton>
      </nav>
    </div>
  </PageContainer>
</template>

<style scoped>
.page-heading { margin-bottom: 28px; }
.eyebrow { color: #a78aff; font-size: 10px; font-weight: 800; letter-spacing: 1.8px; }
h1 { margin: 10px 0; color: #f5f3fa; font: 800 clamp(30px, 5vw, 44px) 'Manrope', sans-serif; letter-spacing: -1.5px; }
.page-heading p { max-width: 620px; margin: 0; color: #9b95a5; font-size: 14px; line-height: 1.7; }
.catalog-toolbar { display: flex; align-items: center; gap: 16px; margin-bottom: 24px; }
.search-field { display: flex; align-items: center; gap: 10px; width: min(100%, 520px); padding: 0 14px; border: 1px solid #393047; border-radius: 10px; background: #14121a; color: #aaa2b5; }
.search-field:focus-within { border-color: #a879ff; box-shadow: 0 0 0 3px #a879ff1f; }
.search-field > span { font-size: 22px; }
.search-field input { width: 100%; min-width: 0; padding: 14px 0; border: 0; outline: 0; color: #fff; background: transparent; font: inherit; font-size: 14px; }
.search-field input::placeholder { color: #777080; }
.results-count { color: #898292; font-size: 12px; }
.artist-grid, .release-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 18px; }
.artist-card, .release-card { min-width: 0; overflow: hidden; border: 1px solid #2d2837; border-radius: 13px; background: #14121a; color: inherit; text-decoration: none; transition: transform .18s, border-color .18s; }
.artist-card:hover, .release-card:hover { transform: translateY(-3px); border-color: #7658b5; }
.artist-card img, .release-card img, .image-placeholder { display: block; width: 100%; aspect-ratio: 1; object-fit: cover; background: #211b2b; }
.image-placeholder { display: grid; place-items: center; color: #9e82e5; font-size: 48px; }
.card-copy { padding: 14px; }
.card-copy h2 { overflow: hidden; margin: 0 0 6px; color: #f0edf5; font-size: 15px; text-overflow: ellipsis; white-space: nowrap; }
.card-copy span { color: #a49bad; font-size: 11px; text-transform: capitalize; }
.card-copy p { overflow: hidden; margin: 8px 0 0; color: #8e8799; font-size: 11px; text-overflow: ellipsis; white-space: nowrap; }
.pagination { display: flex; justify-content: center; align-items: center; gap: 18px; margin: 30px 0 10px; }
.pagination span { color: #aaa2b5; font-size: 12px; }
.refresh-indicator { margin-bottom: 16px; }
@media (max-width: 520px) { .catalog-toolbar { align-items: stretch; flex-direction: column; } .pagination { gap: 8px; } }
</style>
