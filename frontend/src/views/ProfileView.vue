<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ApiError, useAuthStore, getAuthErrorMessage } from '@/stores/auth'
import { useRouter } from 'vue-router'

const auth = useAuthStore()
const router = useRouter()
const user = computed(() => auth.user)

const isLoading = ref(true)
const errorMessage = ref('')
const isEditDialogOpen = ref(false)

const formattedCreatedAt = computed(() => formatDate(user.value?.created_at))
const formattedUpdatedAt = computed(() => formatDate(user.value?.updated_at))

function formatDate(value?: string): string {
  if (!value) return 'Не указана'

  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return 'Не указана'

  return new Intl.DateTimeFormat('ru-RU', {
    day: 'numeric',
    month: 'long',
    year: 'numeric',
  }).format(date)
}

async function loadProfile() {
  isLoading.value = true
  errorMessage.value = ''

  try {
    await auth.fetchMe()
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      await router.replace({ name: 'login', query: { redirect: '/profile' } })
      return
    }

    errorMessage.value = getAuthErrorMessage(
      error,
      'Не удалось загрузить данные профиля. Попробуйте ещё раз.',
    )
  } finally {
    isLoading.value = false
  }
}

function openEditDialog() {
  isEditDialogOpen.value = true
}

function closeEditDialog() {
  isEditDialogOpen.value = false
}

onMounted(loadProfile)
</script>

<template>
  <main class="profile-page">
    <div class="profile-container">
      <header class="page-heading">
        <div>
          <p class="eyebrow">NOISEPLACE / ACCOUNT</p>
          <h1>Мой профиль</h1>
          <p class="page-description">Информация о вашем аккаунте NoisePlace.</p>
        </div>
      </header>

      <section v-if="isLoading" class="state-card" aria-live="polite">
        <span class="loader" aria-hidden="true"></span>
        <p>Загружаем данные профиля…</p>
      </section>

      <section v-else-if="errorMessage" class="state-card error-state" role="alert">
        <div class="state-icon" aria-hidden="true">!</div>
        <h2>Не удалось загрузить профиль</h2>
        <p>{{ errorMessage }}</p>
        <button class="primary-button" type="button" @click="loadProfile">
          Повторить
        </button>
      </section>

      <template v-else-if="user">
        <section class="profile-card">
          <div class="avatar" aria-hidden="true">
            {{ user.username.charAt(0).toUpperCase() }}
          </div>

          <div class="identity">
            <p class="eyebrow">ЛИЧНЫЙ АККАУНТ</p>
            <h2>{{ user.username }}</h2>
            <p class="email">{{ user.email }}</p>
          </div>

          <button class="secondary-button edit-button" type="button" @click="openEditDialog">
            Редактировать профиль
          </button>
        </section>

        <section class="details-card">
          <div class="section-heading">
            <div>
              <p class="eyebrow">ACCOUNT DETAILS</p>
              <h2>Данные аккаунта</h2>
            </div>
            <span class="private-label">Видно только вам</span>
          </div>

          <dl class="details-list">
            <div class="detail-row">
              <dt>Username</dt>
              <dd>{{ user.username }}</dd>
            </div>
            <div class="detail-row">
              <dt>Email</dt>
              <dd>{{ user.email }}</dd>
            </div>
            <div class="detail-row">
              <dt>Дата регистрации</dt>
              <dd>{{ formattedCreatedAt }}</dd>
            </div>
            <div class="detail-row">
              <dt>Последнее обновление</dt>
              <dd>{{ formattedUpdatedAt }}</dd>
            </div>
          </dl>
        </section>

        <section class="future-card">
          <div class="future-icon" aria-hidden="true">♫</div>
          <div>
            <p class="eyebrow">YOUR MUSIC SPACE</p>
            <h2>Ваше пространство в NoisePlace</h2>
            <p>
              Здесь в дальнейшем появятся публичная информация профиля,
              музыкальная библиотека и плейлисты.
            </p>
          </div>
        </section>
      </template>
    </div>

    <div
      v-if="isEditDialogOpen"
      class="modal-backdrop"
      role="presentation"
      @click.self="closeEditDialog"
      @keydown.esc="closeEditDialog"
    >
      <section
        class="edit-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="edit-dialog-title"
      >
        <button class="close-button" type="button" aria-label="Закрыть" @click="closeEditDialog">
          ×
        </button>
        <p class="eyebrow">PROFILE SETTINGS</p>
        <h2 id="edit-dialog-title">Редактирование профиля</h2>
        <p class="dialog-description">
          Форма подготовлена для будущего редактирования. Сейчас backend API
          позволяет получать данные аккаунта, но не предоставляет endpoint для их изменения.
        </p>

        <label for="profile-username">Username</label>
        <input id="profile-username" :value="user?.username" type="text" disabled />

        <label for="profile-email">Email</label>
        <input id="profile-email" :value="user?.email" type="email" disabled />

        <p class="form-hint">
          После появления endpoint редактирования здесь можно будет изменить
          доступные публичные данные профиля.
        </p>

        <div class="dialog-actions">
          <button class="primary-button" type="button" @click="closeEditDialog">
            Понятно
          </button>
        </div>
      </section>
    </div>
  </main>
</template>

<style scoped>
.profile-page {
  min-height: calc(100vh - 75px);
  padding: 48px 24px 72px;
  color: #f5f3f8;
  background: #101014;
}

.profile-container {
  width: min(100%, 920px);
  margin: 0 auto;
}

.page-heading {
  margin-bottom: 30px;
}

.eyebrow {
  margin: 0 0 9px;
  color: #a78bfa;
  font-size: 10px;
  font-weight: 800;
  letter-spacing: 1.8px;
}

.page-heading h1 {
  margin: 0;
  font-size: clamp(28px, 4vw, 36px);
}

.page-description,
.dialog-description {
  color: #a49eae;
  line-height: 1.65;
}

.page-description {
  margin: 9px 0 0;
}

.profile-card,
.details-card,
.future-card,
.state-card {
  border: 1px solid #302b39;
  border-radius: 16px;
  background: #17151d;
}

.profile-card {
  display: flex;
  align-items: center;
  gap: 22px;
  padding: 28px;
}

.avatar {
  display: grid;
  flex: 0 0 82px;
  width: 82px;
  height: 82px;
  place-items: center;
  border-radius: 50%;
  background: linear-gradient(135deg, #a855f7, #5926a5);
  color: white;
  font-size: 32px;
  font-weight: 800;
}

.identity {
  min-width: 0;
  flex: 1;
}

.identity h2 {
  overflow-wrap: anywhere;
  margin: 0;
  font-size: 25px;
}

.email {
  margin: 7px 0 0;
  color: #aaa3b4;
  overflow-wrap: anywhere;
}

button {
  border: 0;
  border-radius: 9px;
  padding: 11px 16px;
  font: inherit;
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
}

.primary-button {
  background: #8663ee;
  color: white;
}

.primary-button:hover {
  background: #9879f4;
}

.secondary-button {
  border: 1px solid #514064;
  background: #25212f;
  color: #f5f3f8;
}

.secondary-button:hover {
  background: #342944;
}

.details-card {
  margin-top: 20px;
  padding: 26px 28px;
}

.section-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.section-heading h2,
.future-card h2 {
  margin: 0;
  font-size: 19px;
}

.private-label {
  border: 1px solid #3c3548;
  border-radius: 999px;
  padding: 6px 10px;
  color: #bcb2cb;
  font-size: 11px;
  white-space: nowrap;
}

.details-list {
  margin: 20px 0 0;
}

.detail-row {
  display: flex;
  justify-content: space-between;
  gap: 20px;
  padding: 15px 0;
  border-top: 1px solid #2b2633;
}

.detail-row dt {
  color: #a49eae;
}

.detail-row dd {
  margin: 0;
  color: #f2eef8;
  text-align: right;
  overflow-wrap: anywhere;
}

.future-card {
  display: flex;
  align-items: flex-start;
  gap: 18px;
  margin-top: 20px;
  padding: 25px 28px;
}

.future-icon {
  display: grid;
  flex: 0 0 44px;
  width: 44px;
  height: 44px;
  place-items: center;
  border-radius: 12px;
  background: #2a2038;
  color: #c5a5ff;
  font-size: 25px;
}

.future-card p:last-child {
  max-width: 650px;
  margin: 9px 0 0;
  color: #a49eae;
  line-height: 1.65;
}

.state-card {
  display: flex;
  min-height: 230px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 30px;
  text-align: center;
}

.state-card p {
  max-width: 520px;
  color: #aaa3b4;
  line-height: 1.6;
}

.state-card h2 {
  margin: 14px 0 0;
  font-size: 20px;
}

.error-state {
  border-color: #65404a;
}

.state-icon {
  display: grid;
  width: 38px;
  height: 38px;
  place-items: center;
  border-radius: 50%;
  background: #492b36;
  color: #ffb4c1;
  font-weight: 800;
}

.loader {
  width: 28px;
  height: 28px;
  border: 3px solid #463b58;
  border-top-color: #a78bfa;
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

.modal-backdrop {
  position: fixed;
  inset: 0;
  z-index: 200;
  display: grid;
  place-items: center;
  padding: 20px;
  background: #050408d9;
}

.edit-dialog {
  position: relative;
  width: min(100%, 480px);
  padding: 30px;
  border: 1px solid #463b55;
  border-radius: 16px;
  background: #1b1822;
  box-shadow: 0 24px 80px #0008;
}

.edit-dialog h2 {
  margin: 0;
  font-size: 23px;
}

.dialog-description {
  margin: 12px 0 22px;
  font-size: 13px;
}

.edit-dialog label {
  display: block;
  margin: 16px 0 7px;
  color: #c9c1d3;
  font-size: 12px;
  font-weight: 700;
}

.edit-dialog input {
  box-sizing: border-box;
  width: 100%;
  padding: 12px;
  border: 1px solid #3c3548;
  border-radius: 8px;
  background: #121016;
  color: #a49eae;
}

.form-hint {
  margin: 16px 0 0;
  color: #91899d;
  font-size: 12px;
  line-height: 1.6;
}

.dialog-actions {
  display: flex;
  justify-content: flex-end;
  margin-top: 22px;
}

.close-button {
  position: absolute;
  top: 14px;
  right: 14px;
  padding: 3px 8px;
  background: transparent;
  color: #aaa3b4;
  font-size: 25px;
}

@media (max-width: 640px) {
  .profile-page {
    padding: 32px 16px 52px;
  }

  .profile-card {
    align-items: flex-start;
    flex-wrap: wrap;
    padding: 22px;
  }

  .avatar {
    flex-basis: 64px;
    width: 64px;
    height: 64px;
    font-size: 26px;
  }

  .identity {
    flex-basis: calc(100% - 90px);
  }

  .identity h2 {
    font-size: 21px;
  }

  .edit-button {
    width: 100%;
  }

  .details-card,
  .future-card {
    padding: 22px;
  }

  .section-heading {
    align-items: flex-start;
    flex-direction: column;
  }

  .detail-row {
    flex-direction: column;
    gap: 6px;
  }

  .detail-row dd {
    text-align: left;
  }

  .future-card {
    flex-direction: column;
  }

  .edit-dialog {
    padding: 26px 22px;
  }
}
</style>
