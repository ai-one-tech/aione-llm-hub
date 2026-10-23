import { useEffect } from 'react'
import { Link } from '@tanstack/react-router'
import { Building2, ChevronsUpDown, Settings2 } from 'lucide-react'
import { useCurrentWorkspace, useWorkspaces } from '@/hooks/use-workspace'
import { useAuthStore } from '@/stores/auth-store'
import { useWorkspaceStore } from '@/stores/workspace-store'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from '@/components/ui/sidebar'

// 侧边栏顶部的工作空间切换器；切换后写入本地存储，各页面查询 key 带 workspaceId 自动刷新。
export function WorkspaceSwitcher() {
  const { isMobile } = useSidebar()
  const isSuper = !!useAuthStore((s) => s.auth.user?.isSuper)
  const { data: workspaces } = useWorkspaces()
  const current = useCurrentWorkspace()
  const { workspaceId, setWorkspaceId } = useWorkspaceStore()

  // 未选择或所选空间已被删除时，自动选中第一个；列表为空则清空。
  useEffect(() => {
    if (!workspaces) return
    if (workspaces.length === 0) {
      if (workspaceId != null) setWorkspaceId(null)
    } else if (!workspaces.some((w) => w.id === workspaceId)) {
      setWorkspaceId(workspaces[0].id)
    }
  }, [workspaces, workspaceId, setWorkspaceId])

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton
              size='lg'
              className='data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground'
            >
              <div className='flex aspect-square size-8 items-center justify-center rounded-lg bg-sidebar-primary text-sidebar-primary-foreground'>
                <Building2 className='size-4' />
              </div>
              <div className='grid flex-1 text-start text-sm leading-tight'>
                <span className='truncate font-semibold'>
                  {current?.name ?? '未选择工作空间'}
                </span>
                <span className='truncate text-xs'>
                  {current?.code ?? 'AiOne LLM Hub'}
                </span>
              </div>
              <ChevronsUpDown className='ms-auto' />
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            className='w-(--radix-dropdown-menu-trigger-width) min-w-56 rounded-lg'
            align='start'
            side={isMobile ? 'bottom' : 'right'}
            sideOffset={4}
          >
            <DropdownMenuLabel className='text-xs text-muted-foreground'>
              切换工作空间
            </DropdownMenuLabel>
            {(workspaces ?? []).map((w) => (
              <DropdownMenuItem
                key={w.id}
                onClick={() => setWorkspaceId(w.id)}
                className='gap-2 p-2'
              >
                <span className='flex-1 truncate'>{w.name}</span>
                <span className='text-xs text-muted-foreground'>{w.code}</span>
              </DropdownMenuItem>
            ))}
            {workspaces?.length === 0 && (
              <div className='px-2 py-1.5 text-sm text-muted-foreground'>
                {isSuper ? '暂无工作空间' : '暂无可访问的工作空间，请联系管理员分配'}
              </div>
            )}
            <DropdownMenuSeparator />
            <DropdownMenuItem asChild className='gap-2 p-2'>
              <Link to='/workspaces'>
                <Settings2 className='size-4' />
                管理工作空间
              </Link>
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  )
}
