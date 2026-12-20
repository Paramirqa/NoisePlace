<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import PageContainer from '@/components/ui/PageContainer.vue'
import UiCard from '@/components/ui/UiCard.vue'
import UiButton from '@/components/ui/UiButton.vue'
import LoadingIndicator from '@/components/ui/LoadingIndicator.vue'
import { usersApi, type PublicUserProfile } from '@/api/users'

const route = useRoute()
const profile = ref<PublicUserProfile | null>(null)
const loading = ref(true)
const errorMessage = ref('')

async function loadProfile() {
  loading.value = true
  errorMessage.value = ''
  try {
    profile.value = await usersApi.getPublicProfile(String(route.params.username))
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : 'Не удалось загрузить профиль.'
  } finally {
    loading.value = false
  }
}

onMounted(loadProfile)
</script>

<template>
  <PageContainer>
    <LoadingIndicator v-if="loading" label="Загружаем профиль..." size="large" />
    <UiCard v-else-if="errorMessage" class="state-card">
      <h1>Профиль не найден</h1>
      <p>{{ errorMessage }}</p>
      <UiButton variant="secondary" @click="loadProfile">Повторить</UiButton>
    </UiCard>
    <UiCard v-else-if="profile && !profile.is_profile_public" class="state-card">
      <h1>Профиль скрыт</h1>
      <p>Пользователь предпочёл не показывать свой профиль публично.</p>
    </UiCard>
    <UiCard v-else-if="profile" class="profile-card">
      <div class="avatar" aria-hidden="true">{{ (profile.display_name || profile.username).charAt(0).toLocaleUpperCase('ru') }}</div>
      <span class="eyebrow">NOISEPLACE / COMMUNITY</span>
      <h1>{{ profile.display_name || profile.username }}</h1>
      <p class="username">@{{ profile.username }}</p>
      <section class="about-section">
        <h2>О себе</h2>
        <p>{{ profile.bio || 'Пользователь пока не добавил описание.' }}</p>
      </section>
      <p class="joined">На NoisePlace с {{ new Date(profile.created_at).toLocaleDateString('ru-RU') }}</p>
    </UiCard>
  </PageContainer>
</template>

<style scoped>
.state-card, .profile-card { max-width: 760px; }
.state-card h1, .profile-card h1 { margin: 12px 0 8px; color: #f5f3fa; font: 800 clamp(28px, 5vw, 40px) 'Manrope', sans-serif; }
.state-card p, .about-section p { color: #a49bad; font-size: 13px; line-height: 1.7; white-space: pre-wrap; }
.avatar { width: 76px; height: 76px; display: grid; place-items: center; margin-bottom: 24px; border-radius: 50%; color: white; background: linear-gradient(145deg, #a78aff, #4a326e); font: 800 30px 'Manrope', sans-serif; }
.eyebrow { color: #a78aff; font-size: 10px; font-weight: 800; letter-spacing: 1.8px; }
.username, .joined { color: #81798d; font-size: 12px; }
.about-section { margin-top: 28px; padding-top: 22px; border-top: 1px solid #302a39; }
.about-section h2 { color: #f1edf8; font-size: 16px; }
.joined { margin: 24px 0 0; }
</style>
