import { create } from 'zustand'

interface AuthState {
  auth: {
    user: { username: string } | null
    setUser: (user: { username: string } | null) => void
    reset: () => void
  }
}

// 会话由后端 HttpOnly Cookie 维护；这里只缓存当前账号名用于展示。
export const useAuthStore = create<AuthState>()((set) => ({
  auth: {
    user: null,
    setUser: (user) => set((s) => ({ auth: { ...s.auth, user } })),
    reset: () => set((s) => ({ auth: { ...s.auth, user: null } })),
  },
}))
