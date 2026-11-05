import { toast } from 'sonner'
import { sceneApi } from '@/api/client'

export function exportScenes(ids: number[], onDone: () => void) {
  return sceneApi.exportScenes(ids).then((data) => {
    const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `scenes-${new Date().toISOString().slice(0, 10)}.json`
    a.click()
    URL.revokeObjectURL(url)
    toast.success(`已导出 ${data.scenes.length} 个场景`)
    onDone()
  })
}

export function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  URL.revokeObjectURL(url)
}

export async function exportScenesExcel(ids: number[], onDone: () => void) {
  saveBlob(await sceneApi.exportExcel(ids), `scenes-${new Date().toISOString().slice(0, 10)}.xlsx`)
  toast.success('已导出 Excel（仅当前生效版本）')
  onDone()
}
