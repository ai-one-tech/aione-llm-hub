## 1. 路由与菜单

- [ ] 1.1 新建 `apps/web/src/routes/_authenticated/dashboard/index.tsx`，渲染原 `Dashboard`；运行 `pnpm --filter @aione/web build`（或 dev 启动）确认 `routeTree.gen.ts` 自动包含 `/dashboard`，且访问 `/dashboard` 显示原用量统计
- [ ] 1.2 修改 `sidebar-data.ts`：最前新增「总览」（url `/`）分组项，「用量统计」改为 `/dashboard`；读取 `nav-group.tsx` 确认 `/` 为精确匹配，否则修正；验证 `/` 仅「总览」高亮、`/dashboard` 仅「用量统计」高亮
- [ ] 1.3 将 `routes/_authenticated/index.tsx` 的组件改为新建的总览页；验证登录后默认落地为总览，带 `redirect` 登录仍回到原地址

## 2. 总览流程图

- [ ] 2.1 新建 `features/overview/nodes.ts`：以常量声明节点（id、标题、说明、图标、`to?`、分组、`superOnly?`）与边列表，路径与侧边栏保持一致；验证类型检查通过（`pnpm --filter @aione/web exec tsc -b`）
- [ ] 2.2 实现 `features/overview/flow-node.tsx`：可跳转节点使用 `Link` 并有悬停/聚焦样式，说明性节点为非交互元素；验证键盘 Tab + 回车可跳转、说明性节点无 pointer 样式
- [ ] 2.3 实现 `features/overview/flow-edges.tsx`：基于节点 `getBoundingClientRect` 与 `ResizeObserver` 绘制带箭头的 SVG 连线，窄屏（<768px）隐藏；验证调整窗口宽度后连线不错位
- [ ] 2.4 实现 `features/overview/index.tsx`：角色定位卡（平台定位、当前账号角色、当前工作空间，无工作空间显示「未选择」）+ 上游 / 平台功能分组 / 下游布局，使用 `PageShell`；验证页面展示主链路 调用方 → 虚拟密钥 → 场景 → 供应商，日志/用量/评测/访问控制/平台配置分组齐全
- [ ] 2.5 「用户」节点按 `isSuper` 过滤；验证以普通管理员登录时不出现「用户」节点、超级管理员可见且跳转 `/users`
- [ ] 2.6 窄屏纵向堆叠并保留「下一环节」文字提示；在 375px 宽度视口手动验证所有节点可达、可点击

## 3. 测试与文档

- [ ] 3.1 为总览页补充组件测试（vitest）：节点点击/链接 `href` 正确、非超级管理员无「用户」节点、无工作空间时不报错；运行 `pnpm --filter @aione/web test` 中相关用例通过
- [ ] 3.2 运行 `pnpm --filter @aione/web lint` 与 `tsc -b`，确认无新增告警
- [ ] 3.3 在 README / 概要设计中同步说明「默认首页为总览，用量统计位于 /dashboard」（若文中有相关描述）；验证文档表述与实际路径一致
