import { Link } from '@tanstack/react-router'
import { ArrowLeft } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { ConfigDrawer } from '@/components/config-drawer'
import { DocsDialog } from '@/components/docs-dialog'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ProfileDropdown } from '@/components/profile-dropdown'
import { Search } from '@/components/search'
import { ThemeSwitch } from '@/components/theme-switch'
import { VersionBadge } from '@/components/version-badge'

type PageShellProps = {
  title: string
  description?: React.ReactNode
  actions?: React.ReactNode
  /** 返回目标路径；传入后在标题左侧显示无边框返回按钮 */
  backTo?: string
  /** 附加到内容区容器的 class（如收紧顶部留白） */
  mainClassName?: string
  /** 固定为一屏高度，页面本身不滚动，由内容区自行处理滚动 */
  fixed?: boolean
  children: React.ReactNode
}

/** 统一页面骨架：顶栏（搜索/主题/账号）+ 标题区 + 内容区。 */
export function PageShell({ title, description, actions, backTo, mainClassName, fixed, children }: PageShellProps) {
  return (
    <>
      <Header>
        <Search placeholder='搜索页面' />
        <div className='ms-auto flex items-center gap-4'>
          <VersionBadge />
          <DocsDialog />
          <ThemeSwitch />
          <ConfigDrawer />
          <ProfileDropdown />
        </div>
      </Header>
      <Main fixed={fixed} className={mainClassName}>
        <div className='mb-6 flex shrink-0 flex-wrap items-end justify-between gap-2'>
          <div className='flex items-center gap-2'>
            {backTo && (
              <Button variant='ghost' size='icon' className='size-8' asChild>
                <Link to={backTo} aria-label='返回' title='返回'>
                  <ArrowLeft />
                </Link>
              </Button>
            )}
            <div>
              <h2 className='text-2xl font-bold tracking-tight'>{title}</h2>
              {description && (
                <p className='text-muted-foreground'>{description}</p>
              )}
            </div>
          </div>
          {actions && <div className='flex items-center gap-2'>{actions}</div>}
        </div>
        {children}
      </Main>
    </>
  )
}
