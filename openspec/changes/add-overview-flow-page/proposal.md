## Why

管理端登录后直接落在「用量统计」，新用户看不出平台在调用链路中的角色，也不清楚「调用方 → 虚拟密钥 → 场景 → 供应商」这条链路各环节分别在哪个菜单里配置。需要一个默认入口页，用一张流程图把平台定位、上下游和各功能模块串起来，并能一键跳转。

## What Changes

- 左侧菜单新增「总览」入口，作为登录后的默认落地页（路由 `/`）。
- 新增流程图页面，展示：
  - **角色定位**：平台是统一 LLM 调用网关（业务只认 `sceneCode`），并展示当前登录账号的角色（超级管理员 / 普通管理员）及当前工作空间。
  - **上游**：业务系统（调用方）经 OpenAI 兼容入口、携带虚拟密钥接入。
  - **下游**：模型供应商与模型（OpenAI 兼容 / Anthropic 等）。
  - **功能设置**：网关（场景、虚拟密钥、调试台）、可观测（请求日志、用量统计）、评测（评测集、评测任务）、访问控制（工作空间、用户）、平台配置（供应商与模型、系统设置）。
- 流程图中的每个功能节点点击后跳转到对应页面；用户节点仅超级管理员可见/可点，与侧边栏规则一致。
- **BREAKING**：「用量统计」原占用 `/`，改为 `/dashboard`；侧边栏同步更新。直接访问旧的 `/` 将看到总览而不是用量统计。

## Capabilities

### New Capabilities
- `overview-flow-page`: 默认总览流程图页面，展示平台角色定位、上下游与功能模块，并提供到各功能页的跳转。

### Modified Capabilities
<!-- 无：现有 openspec/specs 中没有已归档的前端导航能力，用量统计页的行为本身不变，仅路径调整 -->

## Impact

- 前端 `apps/web`：
  - 新增 `src/features/overview/`（页面与流程图组件）、`src/routes/_authenticated/dashboard/index.tsx`（用量统计新路由）。
  - 修改 `src/routes/_authenticated/index.tsx`（指向总览）、`src/components/layout/data/sidebar-data.ts`（新增「总览」、用量统计改 `/dashboard`）、`routeTree.gen.ts`（自动生成）。
  - 登录后默认跳转、404/403 页面的「返回首页」均自然落到总览，无需改动。
- 后端：无改动，不新增接口。
- 依赖：不新增第三方依赖（使用已有 React + Tailwind + TanStack Router 实现）。
- 文档：README / 概要设计中如提及「首页为用量统计」处需同步（若有）。
