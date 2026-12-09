import { defineStore } from 'pinia'
import { computed, ref } from 'vue'

export interface User {
  id: number | string
  username: string
  email: string
  created_at?: string
  updated_at?: string
}

interface TokenResponse {
  access_token: string
  token_type: 'Bearer'
  expires_in: number
}

export class ApiError extends Error {
  constructor(
    message: string,
    public readonly status: number,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

const API_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080/api/v1').replace(/\/$/, '')
const TOKEN_KEY = 'access_token'

function readStoredToken(): string | null {
  try {
    return sessionStorage.getItem(TOKEN_KEY)
  } catch {
    return null
  }
}

function saveToken(value: string | null) {
  try {
    if (value) sessionStorage.setItem(TOKEN_KEY, value)
    else sessionStorage.removeItem(TOKEN_KEY)
  } catch {
    // The app remains usable for the current page even if storage is unavailable.
  }
}

async function request<T>(
  endpoint: string,
  options: RequestInit = {},
  authenticated = false,
): Promise<T> {
  const headers = new Headers(options.headers)
  if (options.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  if (authenticated) {
    const token = readStoredToken()
    if (token) headers.set('Authorization', `Bearer ${token}`)
  }

  let response: Response
  try {
    response = await fetch(`${API_URL}${endpoint}`, {
      ...options,
      headers,
    })
  } catch {
    throw new ApiError('Не удалось связаться с сервером. Проверьте подключение и попробуйте ещё раз.', 0)
  }

  if (response.status === 204) return undefined as T

  const data = await response.json().catch(() => ({})) as {
    error?: string
    message?: string
  }

  if (!response.ok) {
    const fallback =
      response.status === 401 ? 'Неверный email или пароль.' :
      response.status === 403 ? 'У вас недостаточно прав для этого действия.' :
      response.status === 409 ? 'Пользователь с таким username или email уже существует.' :
      response.status >= 500 ? 'На сервере произошла ошибка. Попробуйте позже.' :
      'Не удалось выполнить запрос.'

    throw new ApiError(data.error || data.message || fallback, response.status)
  }

  return data as T
}

export function getAuthErrorMessage(error: unknown, fallback: string): string {
  if (!(error instanceof ApiError)) {
    return error instanceof Error ? error.message : fallback
  }

  // Keep backend/internal details out of the interface.
  if (error.status === 0) return error.message
  if (error.status === 400) return 'Проверьте введённые данные.'
  if (error.status === 401) return 'Неверный email или пароль. Проверьте данные и попробуйте ещё раз.'
  if (error.status === 403) return 'Доступ запрещён.'
  if (error.status === 409) return 'Пользователь с таким username или email уже существует.'
  if (error.status >= 500) return 'Сервис временно недоступен. Попробуйте позже.'
  return fallback
}

export const useAuthStore = defineStore('auth', () => {
  const token = ref<string | null>(readStoredToken())
  const user = ref<User | null>(null)
  const isAuthenticated = computed(() => user.value !== null)
  const loading = ref(false)
  const initialized = ref(false)

  function clearAuth() {
    token.value = null
    user.value = null
    saveToken(null)
  }

  async function fetchMe(): Promise<User | null> {
    const currentToken = readStoredToken()
    token.value = currentToken

    if (!currentToken) {
      clearAuth()
      return null
    }

    try {
      const userData = await request<User>('/users/me', { method: 'GET' }, true)
      user.value = userData
      return userData
    } catch (error) {
      user.value = null
      if (error instanceof ApiError && error.status === 401) {
        clearAuth()
      }
      throw error
    }
  }

  async function initializeAuth() {
    if (initialized.value) return
    initialized.value = true

    if (!readStoredToken()) {
      clearAuth()
      return
    }

    try {
      await fetchMe()
    } catch {
      // A 401 clears the token. Network/server errors keep it for a later retry,
      // but the user is not considered authenticated until /users/me succeeds.
    }
  }

  async function login(email: string, password: string) {
    loading.value = true
    try {
      const data = await request<TokenResponse>('/auth/login', {
        method: 'POST',
        body: JSON.stringify({ email, password }),
      })

      if (!data.access_token || data.token_type !== 'Bearer') {
        throw new ApiError('Сервер вернул некорректный ответ авторизации.', 500)
      }

      token.value = data.access_token
      saveToken(data.access_token)
      user.value = null

      return await fetchMe()
    } finally {
      loading.value = false
    }
  }

  async function register(username: string, email: string, password: string) {
    loading.value = true
    try {
      await request<User>('/auth/register', {
        method: 'POST',
        body: JSON.stringify({ username, email, password }),
      })

      // The registration endpoint returns a user, not a JWT.
      // Sign in after successful registration.
      return await login(email, password)
    } finally {
      loading.value = false
    }
  }

  function logout() {
    clearAuth()
    initialized.value = true
  }

  return {
    token,
    user,
    isAuthenticated,
    loading,
    initialized,
    register,
    login,
    logout,
    fetchMe,
    initializeAuth,
  }
})
