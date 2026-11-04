import { useQuery } from '@tanstack/react-query'
import { invitationApi } from '@/api/client'

const inviteRe = /^\/invitations\/([^/?#]+)/

/** 邮箱参数缺失时，若回跳地址是邀请页，则按邀请 token 取被邀请人的邮箱。 */
export function useInviteEmail(email?: string, redirect?: string) {
  const token = !email ? inviteRe.exec(redirect ?? '')?.[1] : undefined
  const { data } = useQuery({
    queryKey: ['invitation', token],
    queryFn: () => invitationApi.preview(token!),
    enabled: !!token,
    retry: false,
  })
  return email || data?.email
}
