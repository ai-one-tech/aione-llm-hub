import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { Settings } from '@/features/settings'

export const Route = createFileRoute('/_authenticated/settings/')({
  // 系统设置仅超级管理员可进入（父路由已在 beforeLoad 中写入当前用户）
  beforeLoad: () => {
    if (!useAuthStore.getState().auth.user?.isSuper) throw redirect({ to: '/403' })
  },
  component: Settings,
})
