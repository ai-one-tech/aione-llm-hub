import {
  Building2,
  Cpu,
  KeyRound,
  LayoutDashboard,
  ScrollText,
  Settings,
  Sparkles,
} from 'lucide-react'
import { type SidebarData } from '../types'

export const sidebarData: SidebarData = {
  navGroups: [
    {
      title: '概览',
      items: [{ title: '用量看板', url: '/', icon: LayoutDashboard }],
    },
    {
      title: '工作空间',
      items: [
        { title: 'Scene 场景', url: '/scenes', icon: Sparkles },
        { title: 'API Key', url: '/api-keys', icon: KeyRound },
        { title: '调用日志', url: '/call-logs', icon: ScrollText },
      ],
    },
    {
      title: '平台管理',
      items: [
        { title: '工作空间管理', url: '/workspaces', icon: Building2 },
        { title: '供应商与模型', url: '/providers', icon: Cpu },
        { title: '系统设置', url: '/settings', icon: Settings },
      ],
    },
  ],
}
