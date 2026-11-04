import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { modelApi, providerApi } from '@/api/client'
import { SearchSelect, type SearchOption } from '@/components/search-select'
import { useWorkspaceId } from '@/hooks/use-workspace'

type Props = {
  /** 模型 id（字符串），空串表示未选 */
  value: string
  onChange: (v: string) => void
  /** 空值选项文案（如「不降级」「不覆盖」）；allowEmpty=false 时仅作占位 */
  emptyLabel?: string
  allowEmpty?: boolean
  /** 需要排除的模型 id（如降级模型排除主模型） */
  exclude?: string[]
  disabled?: boolean
}

/**
 * 可搜索的模型选择器：按供应商分组，只列出「启用的模型 + 启用的供应商」。
 * 搜索匹配 模型名 / 上游标识 / 供应商名；当前已选但已停用的模型仍保留，避免回显丢失。
 */
export function ModelSelect({ value, onChange, emptyLabel = '请选择模型', allowEmpty = true, exclude, disabled }: Props) {
  const ws = useWorkspaceId()
  const models = useQuery({ queryKey: ['models', ws], queryFn: () => modelApi.list() })
  const providers = useQuery({ queryKey: ['providers', ws], queryFn: providerApi.list })

  const options = useMemo<SearchOption[]>(() => {
    const pmap = new Map((providers.data ?? []).map((p) => [p.id, p]))
    return (models.data ?? [])
      .filter((m) => {
        const id = String(m.id)
        if (exclude?.includes(id)) return false
        if (id === value) return true
        return m.status === 'active' && pmap.get(m.providerId)?.status === 'active'
      })
      .map((m) => {
        const pname = pmap.get(m.providerId)?.name ?? '未知供应商'
        const off = m.status !== 'active' || pmap.get(m.providerId)?.status !== 'active' ? '（已停用）' : ''
        return {
          value: String(m.id),
          label: `${pname} / ${m.name}${off}`,
          itemLabel: `${m.name}${off}`,
          group: pname,
          hint: m.modelId,
          keywords: `${pname} ${m.name} ${m.modelId}`,
        }
      })
  }, [models.data, providers.data, value, exclude])

  return (
    <SearchSelect
      value={value}
      onChange={onChange}
      options={options}
      allLabel={emptyLabel}
      allowEmpty={allowEmpty}
      disabled={disabled}
      large
      placeholder='搜索模型名 / 标识 / 供应商…'
    />
  )
}
