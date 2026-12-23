import { createFileRoute, redirect } from '@tanstack/react-router'
import { useAuthStore } from '@/stores/auth-store'
import { AuditLogs } from '@/features/audit'

export const Route = createFileRoute('/_authenticated/audit/')({
  // 审计仅超级管理员可进入
  beforeLoad: () => {
    if (!useAuthStore.getState().auth.user?.isSuper) throw redirect({ to: '/403' })
  },
  component: AuditLogs,
})
