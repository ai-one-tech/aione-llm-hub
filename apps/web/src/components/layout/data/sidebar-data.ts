import {
  Activity,
  Building2,
  ClipboardList,
  Cpu,
  Database,
  FlaskConical,
  ListChecks,
  KeyRound,
  LayoutDashboard,
  Network,
  Plug,
  ScrollText,
  MessageSquareText,
  Settings,
  Sparkles,
  Users,
} from 'lucide-react'
import { type SidebarData } from '../types'

// 仅超级管理员可见/可进入的页面
export const superOnlyUrls = ['/users', '/settings', '/sql-console', '/audit']

export const sidebarData: SidebarData = {
  navGroups: [
    {
      title: '概览',
      items: [{ title: '总览', url: '/', icon: Network }],
    },
    {
      title: '网关',
      items: [
        { title: '场景', url: '/scenes', icon: Sparkles },
        { title: '虚拟密钥', url: '/api-keys', icon: KeyRound },
        { title: 'MCP 令牌', url: '/mcp-tokens', icon: Plug },
        { title: '调试台', url: '/playground', icon: MessageSquareText },
      ],
    },
    {
      title: '可观测',
      items: [
        { title: '实时监控', url: '/realtime', icon: Activity },
        { title: '用量统计', url: '/dashboard', icon: LayoutDashboard },
        { title: '请求日志', url: '/call-logs', icon: ScrollText },
      ],
    },
    {
      title: '评测',
      items: [
        { title: '评测集', url: '/eval-datasets', icon: FlaskConical },
        { title: '评测任务', url: '/eval-tasks', icon: ListChecks },
      ],
    },
    {
      title: '设置',
      items: [
        { title: '供应商与模型', url: '/providers', icon: Cpu },
        { title: '工作空间', url: '/workspaces', icon: Building2 },
      ],
    },
    {
      title: '超管',
      items: [
        { title: '用户', url: '/users', icon: Users },
        { title: '数据库管理', url: '/sql-console', icon: Database },
        { title: '审计', url: '/audit', icon: ClipboardList },
        { title: '系统设置', url: '/settings', icon: Settings },
      ],
    },
  ],
}
