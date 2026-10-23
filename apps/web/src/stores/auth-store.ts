import { create } from 'zustand'

interface AuthState {
  auth: {
    user: { username: string; isSuper?: boolean } | null
    setUser: (user: { username: string; isSuper?: boolean } | null) => void
    reset: () => void
  }
}

// 会话由后端 HttpOnly Cookie 维护；这里只缓存当前账号名与是否超级管理员。
export const useAuthStore = create<AuthState>()((set) => ({
  auth: {
    user: null,
    setUser: (user) => set((s) => ({ auth: { ...s.auth, user } })),
    reset: () => set((s) => ({ auth: { ...s.auth, user: null } })),
  },
}))
