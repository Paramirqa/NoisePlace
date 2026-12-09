<script setup lang="ts">
import { ref } from 'vue'
import { useAuthStore } from '@/stores/auth'
import { useRouter } from 'vue-router'

const auth = useAuthStore()
const router = useRouter()
const search = ref('')

function handleLogout() {
  auth.logout()
  router.push('/')
}

function handleSearch() {
  const query = search.value.trim()
  if (query) router.push({ name: 'search', query: { q: query } })
}
</script>

<template>
  <header class="header">
    <div class="header-container">
      <RouterLink to="/" class="logo" aria-label="NoisePlace — главная">
        <span class="logo-icon">N</span>
        <span>noise<span class="logo-accent">place</span></span>
      </RouterLink>

      <nav class="navigation" aria-label="Основная навигация">
        <RouterLink to="/" class="nav-link" exact-active-class="is-active">Главная</RouterLink>
        <RouterLink to="/artists" class="nav-link" active-class="is-active">Исполнители</RouterLink>
        <RouterLink to="/releases" class="nav-link" active-class="is-active">Релизы</RouterLink>
        <RouterLink v-if="auth.isAuthenticated" to="/library" class="nav-link" active-class="is-active">Моя библиотека</RouterLink>
        <RouterLink v-if="auth.isAuthenticated" to="/profile" class="nav-link" active-class="is-active">Мой профиль</RouterLink>
      </nav>

      <div class="header-actions">
        <form class="search-box" role="search" @submit.prevent="handleSearch">
          <span aria-hidden="true">⌕</span>
          <input v-model="search" aria-label="Поиск по каталогу" placeholder="Найти музыку..." />
          <kbd>↵</kbd>
        </form>

        <div class="auth-actions">
          <template v-if="!auth.isAuthenticated">
            <RouterLink to="/login" class="login-button">Войти</RouterLink>
            <RouterLink to="/register" class="register-button">Регистрация</RouterLink>
          </template>
          <template v-else>
            <RouterLink to="/profile" class="username">{{ auth.user?.username || 'Мой профиль' }}</RouterLink>
            <button class="logout-button" type="button" @click="handleLogout">Выйти</button>
          </template>
        </div>
      </div>
    </div>
  </header>
</template>

<style scoped>
.header {
  position: sticky;
  top: 0;
  z-index: 100;
  width: 100%;
  background: #0e0d13;
  border-bottom: 1px solid #24212b;
}
.header-container {
  width: min(100%, 1600px);
  min-height: 72px;
  margin: 0 auto;
  padding: 12px clamp(16px, 4vw, 56px);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
}
.logo {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  color: #fff;
  font: 800 21px 'Manrope', sans-serif;
  text-decoration: none;
  white-space: nowrap;
}
.logo-icon {
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
  border-radius: 10px;
  background: #8663ee;
  font-size: 19px;
}
.logo-accent { color: #9b87d8; }
.navigation {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: clamp(10px, 1.8vw, 24px);
}
.nav-link {
  color: #96919f;
  text-decoration: none;
  font-size: 12px;
  white-space: nowrap;
  transition: color .2s;
}
.nav-link:hover, .nav-link.is-active { color: #fff; }
.header-actions { display: flex; align-items: center; gap: 12px; }
.search-box {
  width: clamp(150px, 18vw, 240px);
  height: 38px;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 0 11px;
  border: 1px solid #2b2733;
  border-radius: 7px;
  background: #15131b;
  color: #918a9e;
}
.search-box input {
  width: 100%;
  min-width: 0;
  border: 0;
  outline: none;
  color: white;
  background: transparent;
  font-size: 11px;
}
.search-box kbd { color: #777180; font-size: 10px; }
.auth-actions { display: flex; align-items: center; gap: 8px; }
.login-button, .register-button, .logout-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 38px;
  padding: 0 12px;
  border-radius: 7px;
  text-decoration: none;
  white-space: nowrap;
  font-size: 11px;
  font-weight: 700;
  cursor: pointer;
}
.login-button { color: #eee9f8; border: 1px solid #393244; background: #15131b; }
.register-button { color: white; border: 1px solid #8464d7; background: #8464d7; }
.username { color: #eee9f8; font-size: 12px; font-weight: 700; text-decoration: none; }
.logout-button { color: #d1c5ff; background: transparent; border: 1px solid #65509b; }
@media (max-width: 1050px) {
  .header-container { flex-wrap: wrap; gap: 12px; }
  .navigation { order: 3; width: 100%; justify-content: flex-start; overflow-x: auto; padding: 4px 0; }
  .header-actions { margin-left: auto; }
}
@media (max-width: 620px) {
  .header-container { align-items: center; }
  .header-actions { width: 100%; flex-wrap: wrap; }
  .search-box { width: 100%; flex: 1 1 100%; }
  .navigation { gap: 18px; }
  .auth-actions { margin-left: auto; }
  .nav-link { padding: 7px 0; }
}
</style>
