import { AxiosError } from 'axios'
import { toast } from 'sonner'

// 提取后端错误信息：管理端为 {code, message}，调用入口为 OpenAI 风格 {error:{message}}。
export function errorMessage(error: unknown): string {
  if (error instanceof AxiosError) {
    const d = error.response?.data
    if (typeof d?.message === 'string' && d.message) return d.message
    if (typeof d?.error?.message === 'string' && d.error.message) return d.error.message
    if (!error.response) return '无法连接服务器'
  }
  return '操作失败，请重试'
}

// 服务处于安装模式时，业务接口返回 503 + SETUP_REQUIRED
export function isSetupRequired(error: unknown): boolean {
  return (
    error instanceof AxiosError &&
    error.response?.status === 503 &&
    error.response.data?.code === 'SETUP_REQUIRED'
  )
}

export function handleServerError(error: unknown) {
  if (isSetupRequired(error)) return // 由全局逻辑引导到安装向导
  if (error instanceof AxiosError && error.response?.status === 401) return // 由全局会话过期逻辑处理
  toast.error(errorMessage(error))
}
