import {
  Building2,
  Cloud,
  Cpu,
  DoorOpen,
  FlaskConical,
  KeyRound,
  LayoutDashboard,
  ListChecks,
  MessageSquareText,
  Plug,
  ScrollText,
  Settings,
  Sparkles,
  Users,
  Waypoints,
} from 'lucide-react'
import { type LinkProps } from '@tanstack/react-router'

export type FlowNode = {
  id: string
  title: string
  desc: string
  icon: React.ElementType
  /** 有值则节点可点击跳转；无值为说明性节点 */
  to?: LinkProps['to']
  /** 节点下方的补充说明行（如兼容的协议与 SDK） */
  details?: string[]
  /** 点击打开顶栏「文档」弹窗（无页面可跳转时使用） */
  action?: 'docs'
  /** 仅超级管理员可见 */
  superOnly?: boolean
  /** 接入必须配置的核心功能：卡片放大，step 为建议配置顺序 */
  core?: boolean
  step?: number
  /** 窄屏下隐藏了连线，用文字提示下一环节 */
  next?: string
}

export type Side = 'l' | 'r' | 't' | 'b'
export type FlowEdge = { from: string; to: string; fromSide: Side; toSide: Side; label?: string }

export const nodes: Record<string, FlowNode> = {
  caller: {
    id: 'caller',
    title: '业务系统（调用方）',
    desc: '通过 OpenAI / Anthropic 兼容入口调用，model 填 sceneCode，携带虚拟密钥',
    details: [
      'OpenAI 协议：/v1/chat/completions、/v1/responses',
      'Anthropic 协议：/v1/messages',
      '兼容 OpenAI SDK、Anthropic SDK 及任意 HTTP 客户端，只需改 base_url 与 API Key',
      'model 填 sceneCode，JSON 消息作为动态变量',
    ],
    icon: Waypoints,
    next: '→ 虚拟密钥',
  },
  gateway: {
    id: 'gateway',
    title: '网关入口',
    desc: 'OpenAI 兼容入口：解析 sceneCode、渲染提示词、转发与降级',
    icon: DoorOpen,
    action: 'docs',
    next: '→ 虚拟密钥',
  },
  upstream: {
    id: 'upstream',
    title: '模型服务',
    desc: 'OpenAI 兼容服务 / Anthropic 等上游模型',
    icon: Cloud,
  },
  apikey: {
    id: 'apikey',
    title: '虚拟密钥',
    desc: '调用方身份与工作空间归属',
    icon: KeyRound,
    to: '/api-keys',
    core: true,
    step: 3,
    next: '→ 场景',
  },
  scene: {
    id: 'scene',
    title: '场景',
    desc: '提示词、模型与参数，版本不可变',
    icon: Sparkles,
    to: '/scenes',
    core: true,
    step: 2,
    next: '→ 供应商与模型',
  },
  playground: {
    id: 'playground',
    title: '调试台',
    desc: '在线调试场景调用',
    icon: MessageSquareText,
    to: '/playground',
  },
  provider: {
    id: 'provider',
    title: '供应商与模型',
    desc: 'OpenAI 兼容 / Anthropic 等上游模型服务',
    icon: Cpu,
    to: '/providers',
    core: true,
    step: 1,
  },
  logs: {
    id: 'logs',
    title: '请求日志',
    desc: '每次调用的审计与问题定位',
    icon: ScrollText,
    to: '/call-logs',
    next: '→ 用量统计 / 评测集',
  },
  usage: {
    id: 'usage',
    title: '用量统计',
    desc: '写日志时同事务按日累加，无定时任务；token 与费用趋势、排行',
    icon: LayoutDashboard,
    to: '/dashboard',
  },
  datasets: {
    id: 'datasets',
    title: '评测集',
    desc: '从历史调用或 Excel 固化样本',
    icon: FlaskConical,
    to: '/eval-datasets',
    next: '→ 评测任务',
  },
  tasks: {
    id: 'tasks',
    title: '评测任务',
    desc: '回放、评分、对比，择优发布',
    icon: ListChecks,
    to: '/eval-tasks',
    next: '→ 场景（发布新版本）',
  },
  workspaces: {
    id: 'workspaces',
    title: '工作空间',
    desc: '数据隔离的最小单元',
    icon: Building2,
    to: '/workspaces',
  },
  mcp: {
    id: 'mcp',
    title: 'MCP 令牌',
    desc: 'MCP 客户端（如 Claude Code）经 /mcp 管理场景、供应商、日志、密钥与工作空间',
    details: [
      'MCP 客户端以 Authorization: Bearer <令牌> 访问 /mcp',
      '令牌继承创建者权限，默认作用于绑定的工作空间',
    ],
    icon: Plug,
    to: '/mcp-tokens',
  },
  users: {
    id: 'users',
    title: '用户',
    desc: '管理后台账号（仅超级管理员）',
    icon: Users,
    to: '/users',
    superOnly: true,
  },
  settings: {
    id: 'settings',
    title: '系统设置',
    desc: '日志保留、会话等运行参数',
    icon: Settings,
    to: '/settings',
  },
}

/** 动态虚线：调用主链路 + 异步日志。 */
export const edges: FlowEdge[] = [
  { from: 'caller', to: 'gateway', fromSide: 'r', toSide: 'l', label: '调用' },
  { from: 'gateway', to: 'apikey', fromSide: 'r', toSide: 'l', label: '鉴权' },
  { from: 'apikey', to: 'scene', fromSide: 'r', toSide: 'l', label: '路由' },
  { from: 'scene', to: 'provider', fromSide: 'r', toSide: 'l', label: '选模型' },
  { from: 'provider', to: 'upstream', fromSide: 'r', toSide: 'l', label: '转发' },
  { from: 'scene', to: 'logs', fromSide: 'b', toSide: 't', label: '异步记录' },
  { from: 'logs', to: 'usage', fromSide: 'r', toSide: 'l', label: '同事务汇总' },
  { from: 'tasks', to: 'logs', fromSide: 'b', toSide: 't', label: '回放留痕' },
  { from: 'playground', to: 'logs', fromSide: 'b', toSide: 't', label: '调试留痕' },
]

