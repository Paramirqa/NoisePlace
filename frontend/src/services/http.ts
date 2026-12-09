const API_URL = (import.meta.env?.VITE_API_URL || 'http://localhost:8080/api/v1').replace(/\/$/, '')
const TOKEN_KEY = 'access_token'

export class ApiError extends Error {
  readonly status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

function readStoredToken(): string | null {
  try {
    return globalThis.sessionStorage?.getItem(TOKEN_KEY) ?? null
  } catch {
    return null
  }
}

export async function request<T>(endpoint: string, options: RequestInit = {}, authenticated = false): Promise<T> {
  const headers = new Headers(options.headers)
  if (options.body && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json')

  if (authenticated) {
    const token = readStoredToken()
    if (token) headers.set('Authorization', `Bearer ${token}`)
  }

  let response: Response
  try {
    response = await fetch(`${API_URL}${endpoint}`, { ...options, headers })
  } catch {
    throw new ApiError('Не удалось связаться с сервером. Проверьте подключение и попробуйте ещё раз.', 0)
  }

  if (response.status === 204) return undefined as T

  const data = await response.json().catch(() => ({})) as { error?: string; message?: string }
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
