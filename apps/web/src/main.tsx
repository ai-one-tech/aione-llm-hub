import { StrictMode } from 'react'
import ReactDOM from 'react-dom/client'
import { AxiosError } from 'axios'
import {
  MutationCache,
  QueryCache,
  QueryClient,
  QueryClientProvider,
} from '@tanstack/react-query'
import { RouterProvider, createRouter } from '@tanstack/react-router'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'
import { handleServerError, isSetupRequired } from '@/lib/handle-server-error'
import { markSetupRequired } from '@/lib/setup-status'
import { DirectionProvider } from './context/direction-provider'
import { FontProvider } from './context/font-provider'
import { ThemeProvider } from './context/theme-provider'
// Generated Routes
import { routeTree } from './routeTree.gen'
// Styles
import './styles/index.css'

// 会话过期：清理登录态并跳转登录页（带回跳地址）
function handleUnauthorized() {
  const { auth } = useAuthStore.getState()
  const path = router.history.location.pathname
  // 公开页面：未登录是正常状态（邀请页用 401 探测登录态），不提示过期也不跳转
  if (path === '/sign-in' || path === '/sign-up' || path.startsWith('/invitations/')) return
  auth.reset()
  toast.error('登录已过期，请重新登录')
  router.navigate({
    to: '/sign-in',
    search: { redirect: router.history.location.href },
  })
}

// 服务处于安装模式：业务接口返回 SETUP_REQUIRED，引导到安装向导（不提示登录过期）
function handleSetupRequired() {
  markSetupRequired()
  if (router.history.location.pathname !== '/setup') router.navigate({ to: '/setup' })
}

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // 4xx 不重试；网络/5xx 最多重试 2 次
      retry: (failureCount, error) => {
        if (error instanceof AxiosError && (error.response?.status ?? 500) < 500) {
          return false
        }
        return failureCount < 2
      },
      refetchOnWindowFocus: import.meta.env.PROD,
      staleTime: 10 * 1000, // 10s
    },
  },
  queryCache: new QueryCache({
    onError: (error) => {
      if (isSetupRequired(error)) {
        handleSetupRequired()
        return
      }
      if (error instanceof AxiosError) {
        if (error.response?.status === 401) handleUnauthorized()
        else handleServerError(error)
      }
    },
  }),
  mutationCache: new MutationCache({
    onError: (error) => {
      if (isSetupRequired(error)) {
        handleSetupRequired()
        return
      }
      if (error instanceof AxiosError && error.response?.status === 401) {
        handleUnauthorized()
      } else {
        handleServerError(error)
      }
    },
  }),
})

// Create a new router instance
const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: 'intent',
  defaultPreloadStaleTime: 0,
})

// Register the router instance for type safety
declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}

// Render the app
const rootElement = document.getElementById('root')!
if (!rootElement.innerHTML) {
  const root = ReactDOM.createRoot(rootElement)
  root.render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <ThemeProvider>
          <FontProvider>
            <DirectionProvider>
              <RouterProvider router={router} />
            </DirectionProvider>
          </FontProvider>
        </ThemeProvider>
      </QueryClientProvider>
    </StrictMode>
  )
}
