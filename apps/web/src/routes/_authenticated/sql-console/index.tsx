import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { SqlConsole } from '@/features/sql-console'

export const Route = createFileRoute('/_authenticated/sql-console/')({
  // 数据库管理仅超级管理员可进入
  beforeLoad: () => {
    if (!useAuthStore.getState().auth.user?.isSuper) throw redirect({ to: '/403' })
  },
  component: SqlConsole,
})
