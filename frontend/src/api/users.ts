import { ApiError, request } from '@/services/http'

export interface PublicUserProfile {
  id: number
  username: string
  display_name: string | null
  bio: string | null
  is_profile_public: boolean
  is_library_public: boolean
  created_at: string
}

export interface UpdatedUserProfile extends PublicUserProfile {
  updated_at: string
}

export interface UpdateUserProfilePayload {
  display_name?: string | null
  bio?: string | null
}

export const usersApi = {
  getPublicProfile(username: string) {
    return request<PublicUserProfile>(`/users/${encodeURIComponent(username)}`)
  },
  updateMyProfile(payload: UpdateUserProfilePayload) {
    return request<UpdatedUserProfile>('/users/me', {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }, true)
  },
}

export { ApiError }
