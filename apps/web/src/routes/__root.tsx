import { type QueryClient } from '@tanstack/react-query'
import {
  createRootRouteWithContext,
  Outlet,
  redirect,
} from '@tanstack/react-router'
import { ReactQueryDevtools } from '@tanstack/react-query-devtools'
import { TanStackRouterDevtools } from '@tanstack/react-router-devtools'
import { isInitialized } from '@/lib/setup-status'
import { Toaster } from '@/components/ui/sonner'
import { NavigationProgress } from '@/components/navigation-progress'
import { GeneralError } from '@/features/errors/general-error'
import { NotFoundError } from '@/features/errors/not-found-error'

export const Route = createRootRouteWithContext<{
  queryClient: QueryClient
}>()({
  // 安装守卫：未初始化时一律进入 /setup；已初始化后 /setup 不可再进入
  beforeLoad: async ({ context, location }) => {
    const done = await isInitialized(context.queryClient)
    if (!done && location.pathname !== '/setup')
      throw redirect({ to: '/setup' })
    if (done && location.pathname === '/setup')
      throw redirect({ to: '/sign-in' })
  },
  component: () => {
    return (
      <>
        <NavigationProgress />
        <Outlet />
        <Toaster duration={5000} />
        {import.meta.env.MODE === 'development' &&
          import.meta.env.VITE_SHOW_DEVTOOLS === 'true' && (
            <>
              <ReactQueryDevtools buttonPosition='top-left' />
              <TanStackRouterDevtools position='bottom-right' />
            </>
          )}
      </>
    )
  },
  notFoundComponent: NotFoundError,
  errorComponent: GeneralError,
})
