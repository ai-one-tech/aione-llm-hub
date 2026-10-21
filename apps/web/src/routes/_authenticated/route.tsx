import { AxiosError } from 'axios'
import { createFileRoute, redirect } from '@tanstack/react-router'
import { authApi } from '@/api/client'
import { useAuthStore } from '@/stores/auth-store'
import { AuthenticatedLayout } from '@/components/layout/authenticated-layout'

export const Route = createFileRoute('/_authenticated')({
  // 路由守卫：以 /auth/me 判断登录态，401 跳转登录页并带回跳地址
  beforeLoad: async ({ context, location }) => {
    try {
      const me = await context.queryClient.fetchQuery({
        queryKey: ['auth', 'me'],
        queryFn: authApi.me,
        staleTime: 30 * 1000,
      })
      useAuthStore.getState().auth.setUser(me)
    } catch (e) {
      if (e instanceof AxiosError && e.response?.status === 401) {
        useAuthStore.getState().auth.reset()
        throw redirect({ to: '/sign-in', search: { redirect: location.href } })
      }
      throw e
    }
  },
  component: AuthenticatedLayout,
})
