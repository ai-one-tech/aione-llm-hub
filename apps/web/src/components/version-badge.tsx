import { useQuery } from '@tanstack/react-query'
import { versionApi } from '@/api/client'

/** 顶栏右上角显示后端构建版本号；加载失败时不显示。 */
export function VersionBadge() {
  const { data } = useQuery({
    queryKey: ['version'],
    queryFn: versionApi.get,
    staleTime: Infinity,
    retry: false,
  })
  if (!data) return null
  return (
    <span
      className='text-muted-foreground rounded-full border px-3 py-1 font-mono text-xs'
      title={`commit: ${data.commit}\n构建时间: ${data.buildTime}`}
    >
      {data.version}
    </span>
  )
}
