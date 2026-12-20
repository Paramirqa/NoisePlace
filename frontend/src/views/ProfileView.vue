<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import PageContainer from '@/components/ui/PageContainer.vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiButton from '@/components/ui/UiButton.vue'
import LoadingIndicator from '@/components/ui/LoadingIndicator.vue'
import { ApiError, usersApi, type PublicUserProfile } from '@/api/users'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()
const profile = ref<PublicUserProfile | null>(null)
const loading = ref(true)
const saving = ref(false)
const isEditing = ref(false)
const errorMessage = ref('')
const saveError = ref('')
const displayName = ref('')
const bio = ref('')
const savedMessage = ref('')

const displayTitle = computed(() => profile.value?.display_name || auth.user?.username || 'Пользователь')
const initials = computed(() => displayTitle.value.charAt(0).toLocaleUpperCase('ru') || '?')

function beginEditing() {
  displayName.value = profile.value?.display_name ?? ''
  bio.value = profile.value?.bio ?? ''
  saveError.value = ''
  savedMessage.value = ''
  isEditing.value = true
}

function cancelEditing() {
  isEditing.value = false
  saveError.value = ''
  displayName.value = profile.value?.display_name ?? ''
  bio.value = profile.value?.bio ?? ''
}

async function loadProfile() {
  loading.value = true
  errorMessage.value = ''
  try {
    const currentUser = await auth.fetchMe()
    if (!currentUser) {
      errorMessage.value = 'Войдите в аккаунт, чтобы посмотреть профиль.'
      return
    }
    try {
      profile.value = await usersApi.getPublicProfile(currentUser.username)
    } catch (error) {
      // The public endpoint may hide a private profile. Keep the owner page editable.
      if (error instanceof ApiError && error.status === 404) {
        profile.value = {
          id: Number(currentUser.id),
          username: currentUser.username,
          display_name: null,
          bio: null,
          is_profile_public: false,
          is_library_public: false,
          created_at: currentUser.created_at ?? '',
        }
      } else {
        throw error
      }
    }
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : 'Не удалось загрузить профиль.'
  } finally {
    loading.value = false
  }
}

async function saveProfile() {
  saveError.value = ''
  savedMessage.value = ''
  const nextDisplayName = displayName.value.trim()
  const nextBio = bio.value.trim()

  if (nextDisplayName.length > 50) {
    saveError.value = 'Имя должно содержать не более 50 символов.'
    return
  }
  if (nextBio.length > 500) {
    saveError.value = 'Описание должно содержать не более 500 символов.'
    return
  }

  saving.value = true
  try {
    profile.value = await usersApi.updateMyProfile({
      display_name: nextDisplayName || null,
      bio: nextBio || null,
    })
    isEditing.value = false
    savedMessage.value = 'Изменения профиля сохранены.'
  } catch (error) {
    saveError.value = error instanceof ApiError
      ? error.message
      : error instanceof Error ? error.message : 'Не удалось сохранить изменения.'
  } finally {
    saving.value = false
  }
}

onMounted(loadProfile)
</script>

<template>
  <PageContainer>
    <div class="profile-heading">
      <div>
        <span class="eyebrow">NOISEPLACE / ACCOUNT</span>
        <h1>Мой профиль</h1>
        <p>Твоя страница в музыкальном пространстве NoisePlace.</p>
      </div>
      <RouterLink v-if="auth.user?.username" :to="{ name: 'public-profile', params: { username: auth.user.username } }" class="public-link">
        Посмотреть публичную страницу ↗
      </RouterLink>
    </div>

    <LoadingIndicator v-if="loading" label="Загружаем профиль..." size="large" />

    <UiCard v-else-if="errorMessage" class="state-card">
      <div class="state-title">Не удалось загрузить профиль</div>
      <p>{{ errorMessage }}</p>
      <UiButton variant="secondary" @click="loadProfile">Повторить</UiButton>
    </UiCard>

    <template v-else-if="profile">
      <UiCard class="profile-card">
        <div class="profile-top">
          <div class="avatar" aria-hidden="true">{{ initials }}</div>
          <div class="identity">
            <span class="eyebrow">МОЙ АККАУНТ</span>
            <h2>{{ displayTitle }}</h2>
            <p class="username">@{{ profile.username }}</p>
            <p v-if="auth.user?.email" class="email">{{ auth.user.email }}</p>
          </div>
          <UiButton v-if="!isEditing" @click="beginEditing">Редактировать профиль</UiButton>
        </div>

        <p v-if="savedMessage" class="success-message" role="status">{{ savedMessage }}</p>

        <form v-if="isEditing" class="edit-form" @submit.prevent="saveProfile">
          <div class="field">
            <label for="display-name">Отображаемое имя</label>
            <input id="display-name" v-model="displayName" maxlength="50" autocomplete="name" placeholder="Как к тебе обращаться">
            <span class="counter">{{ displayName.length }}/50</span>
          </div>
          <div class="field">
            <label for="profile-bio">О себе</label>
            <textarea id="profile-bio" v-model="bio" maxlength="500" rows="5" placeholder="Расскажи о своих музыкальных интересах"></textarea>
            <span class="counter">{{ bio.length }}/500</span>
          </div>
          <p v-if="saveError" class="error-message" role="alert">{{ saveError }}</p>
          <div class="form-actions">
            <UiButton type="submit" :loading="saving">Сохранить</UiButton>
            <UiButton variant="secondary" :disabled="saving" @click="cancelEditing">Отмена</UiButton>
          </div>
        </form>

        <section v-else class="about-section">
          <h3>О себе</h3>
          <p>{{ profile.bio || 'Пока нет описания профиля.' }}</p>
        </section>

        <div class="profile-meta">
          <span>На NoisePlace с {{ new Date(profile.created_at).toLocaleDateString('ru-RU') }}</span>
          <span :class="profile.is_profile_public ? 'visibility-public' : 'visibility-private'">
            {{ profile.is_profile_public ? 'Профиль публичный' : 'Профиль скрыт' }}
          </span>
        </div>
      </UiCard>
    </template>
  </PageContainer>
</template>

<style scoped>
.profile-heading { display: flex; align-items: end; justify-content: space-between; gap: 20px; margin-bottom: 28px; }
.eyebrow { color: #a78aff; font-size: 10px; font-weight: 800; letter-spacing: 1.8px; }
h1 { margin: 10px 0; color: #f5f3fa; font: 800 clamp(30px, 5vw, 44px) 'Manrope', sans-serif; letter-spacing: -1.5px; }
.profile-heading p { margin: 0; color: #9b95a5; font-size: 14px; }
.public-link { color: #b7a0f4; font-size: 12px; text-decoration: none; white-space: nowrap; }
.public-link:hover { color: white; }
.profile-card { max-width: 850px; }
.profile-top { display: flex; align-items: center; gap: 22px; flex-wrap: wrap; }
.avatar { width: 88px; height: 88px; display: grid; flex: 0 0 auto; place-items: center; border-radius: 50%; color: white; background: linear-gradient(145deg, #a78aff, #4a326e); font: 800 34px 'Manrope', sans-serif; }
.identity { flex: 1; min-width: 180px; }
.identity h2 { margin: 7px 0 4px; color: #f5f3fa; font: 700 25px 'Manrope', sans-serif; }
.username, .email { margin: 3px 0; color: #a49bad; font-size: 13px; }
.about-section { margin-top: 32px; padding-top: 25px; border-top: 1px solid #302a39; }
.about-section h3 { margin: 0 0 10px; color: #f1edf8; font-size: 16px; }
.about-section p, .state-card p { margin: 0; color: #a49bad; font-size: 13px; line-height: 1.7; white-space: pre-wrap; }
.profile-meta { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 12px; margin-top: 28px; padding-top: 18px; border-top: 1px solid #302a39; color: #81798d; font-size: 11px; }
.visibility-public { color: #8bc6a5; }
.visibility-private { color: #c4a4e8; }
.edit-form { display: grid; gap: 20px; max-width: 620px; margin-top: 30px; padding-top: 25px; border-top: 1px solid #302a39; }
.field { display: grid; gap: 8px; }
.field label { color: #e4deee; font-size: 13px; font-weight: 600; }
.field input, .field textarea { width: 100%; box-sizing: border-box; padding: 12px 14px; border: 1px solid #40374e; border-radius: 8px; outline: none; color: white; background: #100e16; font: inherit; font-size: 13px; }
.field input:focus, .field textarea:focus { border-color: #a78aff; box-shadow: 0 0 0 3px #a78aff20; }
.field textarea { resize: vertical; }
.counter { justify-self: end; color: #81798d; font-size: 10px; }
.form-actions { display: flex; flex-wrap: wrap; gap: 10px; }
.error-message { margin: 0; color: #ff8293; font-size: 12px; }
.success-message { margin: 24px 0 0; color: #8bc6a5; font-size: 12px; }
.state-card { max-width: 650px; }
.state-title { margin-bottom: 10px; color: #f5f3fa; font-weight: 700; }
.state-card p { margin-bottom: 18px; }
@media (max-width: 620px) { .profile-heading { align-items: flex-start; flex-direction: column; } .profile-top { align-items: flex-start; } }
</style>
