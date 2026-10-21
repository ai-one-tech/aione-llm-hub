import { ConfigDrawer } from '@/components/config-drawer'
import { DocsDialog } from '@/components/docs-dialog'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'

type PageShellProps = {
  title: string
  description?: React.ReactNode
  actions?: React.ReactNode
  children: React.ReactNode
}

/** 统一页面骨架：顶栏（搜索/主题/账号）+ 标题区 + 内容区。 */
export function PageShell({ title, description, actions, children }: PageShellProps) {
  return (
    <>
      <Header>
        <Search placeholder='搜索页面' />
        <div className='ms-auto flex items-center gap-4'>
          <DocsDialog />
          <ThemeSwitch />
          <ConfigDrawer />
          <ProfileDropdown />
        </div>
      </Header>
      <Main>
        <div className='mb-6 flex flex-wrap items-end justify-between gap-2'>
          <div>
            <h2 className='text-2xl font-bold tracking-tight'>{title}</h2>
            {description && (
              <p className='text-muted-foreground'>{description}</p>
            )}
          </div>
          {actions && <div className='flex items-center gap-2'>{actions}</div>}
        </div>
        {children}
      </Main>
    </>
  )
}
