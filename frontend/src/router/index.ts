import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

import LoginView from '@/views/LoginView.vue'
import RegisterView from '@/views/RegisterView.vue'
import HomeView from '@/views/HomeView.vue'
import ProfileView from '@/views/ProfileView.vue'
import PublicProfileView from '@/views/PublicProfileView.vue'
import SectionView from '@/views/SectionView.vue'
import CatalogView from '@/views/CatalogView.vue'
import ArtistDetailView from '@/views/ArtistDetailView.vue'
import ReleaseDetailView from '@/views/ReleaseDetailView.vue'
import NotFoundView from '@/views/NotFoundView.vue'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: '/', name: 'home', component: HomeView },
    {
      path: '/artists',
      name: 'artists',
      component: CatalogView,
      meta: { title: 'Исполнители', description: 'Открывай новых артистов и знакомься с их музыкой.' },
    },
    {
      path: '/releases',
      name: 'releases',
      component: CatalogView,
      meta: { title: 'Релизы', description: 'Исследуй альбомы, EP и синглы.' },
    },
    { path: '/artists/:id', name: 'artist-detail', component: ArtistDetailView },
    { path: '/releases/:id', name: 'release-detail', component: ReleaseDetailView },
    {
      path: '/search',
      name: 'search',
      component: SectionView,
      meta: { title: 'Поиск', description: 'Поиск по музыкальному каталогу NoisePlace.' },
    },
    {
      path: '/library',
      name: 'library',
      component: SectionView,
      meta: {
        title: 'Моя библиотека',
        description: 'Сохраняй релизы и собирай личную музыкальную коллекцию.',
        requiresAuth: true,
      },
    },
    { path: '/collection', redirect: { name: 'library' } },
    { path: '/playlists', redirect: { name: 'library' } },
    { path: '/favorites', redirect: { name: 'library' } },
    { path: '/profile', name: 'profile', component: ProfileView, meta: { requiresAuth: true } },
    { path: '/users/:username', name: 'public-profile', component: PublicProfileView },
    { path: '/login', name: 'login', component: LoginView, meta: { guestOnly: true } },
    { path: '/register', name: 'register', component: RegisterView, meta: { guestOnly: true } },
    { path: '/:pathMatch(.*)*', name: 'not-found', component: NotFoundView },
  ],
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()

  if (!auth.initialized) {
    await auth.initializeAuth()
  } else if (auth.token && !auth.user) {
    try {
      await auth.fetchMe()
    } catch {
      // A temporary network error does not invalidate the stored token.
    }
  }

  if (to.meta.requiresAuth && !auth.isAuthenticated) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }

  if (to.meta.guestOnly && auth.isAuthenticated) {
    return { name: 'home' }
  }

  return true
})

export default router
