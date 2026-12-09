const API_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080/api/v1').replace(/\/$/, '')

export interface Page<T> {
  items: T[]
  total: number
  limit: number
  offset: number
}

export interface Artist {
  id: number
  name: string
  image_url: string | null
  description: string | null
  sort_name?: string | null
}

export interface ReleaseArtist {
  id: number
  name: string
  role: 'primary' | 'featured' | 'producer'
  position: number
}

export interface Release {
  id: number
  title: string
  release_type: 'album' | 'ep' | 'single' | 'compilation' | 'mixtape' | 'live' | 'other'
  release_date: string | null
  description?: string | null
  cover_url: string | null
  artists: ReleaseArtist[]
}

async function get<T>(path: string): Promise<T> {
  let response: Response
  try {
    response = await fetch(`${API_URL}${path}`, { headers: { Accept: 'application/json' } })
  } catch {
    throw new Error('Не удалось связаться с сервером. Проверьте подключение и попробуйте ещё раз.')
  }

  const data = await response.json().catch(() => ({})) as { error?: string; message?: string }
  if (!response.ok) {
    if (response.status === 404) throw new Error('Запрашиваемая запись не найдена.')
    if (response.status >= 500) throw new Error('Сервис временно недоступен. Попробуйте позже.')
    throw new Error(data.error || data.message || 'Не удалось загрузить данные.')
  }
  return data as T
}

function pageQuery(query: string, limit: number, offset: number): string {
  const params = new URLSearchParams({ limit: String(limit), offset: String(offset) })
  if (query.trim()) params.set('query', query.trim())
  return `?${params.toString()}`
}

export const catalogApi = {
  getArtists(query = '', limit = 20, offset = 0) {
    return get<Page<Artist>>(`/artists${pageQuery(query, limit, offset)}`)
  },
  getReleases(query = '', limit = 20, offset = 0) {
    return get<Page<Release>>(`/releases${pageQuery(query, limit, offset)}`)
  },
  getArtist(id: number) {
    return get<Artist>(`/artists/${id}`)
  },
  getArtistReleases(id: number, limit = 20, offset = 0) {
    return get<Page<Release>>(`/artists/${id}/releases?${new URLSearchParams({ limit: String(limit), offset: String(offset) })}`)
  },
  getRelease(id: number) {
    return get<Release>(`/releases/${id}`)
  },
}
