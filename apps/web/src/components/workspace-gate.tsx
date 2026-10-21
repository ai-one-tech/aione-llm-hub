import { Link } from '@tanstack/react-router'
import { useWorkspaceId, useWorkspaces } from '@/hooks/use-workspace'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'

/** 工作空间级页面的前置检查：未选择工作空间时引导去创建/选择。 */
export function WorkspaceGate({ children }: { children: React.ReactNode }) {
  const id = useWorkspaceId()
  const { isLoading } = useWorkspaces()
  if (id != null) return <>{children}</>
  if (isLoading) return null
  return (
    <Card>
      <CardContent className='flex flex-col items-center gap-3 py-12 text-center'>
        <p className='text-muted-foreground'>
          请先创建并选择一个工作空间，再管理该空间下的资源。
        </p>
        <Button asChild>
          <Link to='/workspaces'>前往工作空间管理</Link>
        </Button>
      </CardContent>
    </Card>
  )
}
