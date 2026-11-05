import { SCENE_TASK_LABEL, type SceneTaskType } from '@/api/types'
import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

// 场景类型配色：推理蓝、嵌入琥珀，列表与详情页一眼区分
const STYLE: Record<SceneTaskType, string> = {
  chat: 'border-blue-300 bg-blue-100 text-blue-700 dark:border-blue-800 dark:bg-blue-950 dark:text-blue-300',
  embedding: 'border-amber-300 bg-amber-100 text-amber-700 dark:border-amber-800 dark:bg-amber-950 dark:text-amber-300',
}

export function SceneTypeBadge({ type, className }: { type: string; className?: string }) {
  return <Badge variant='outline' className={cn(STYLE[type as SceneTaskType], className)}>{SCENE_TASK_LABEL[type as SceneTaskType] ?? type}</Badge>
}
