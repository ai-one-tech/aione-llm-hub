## 1. 配置加载与覆盖文件（后端 infra）

- [x] 1.1 在 `internal/infra/config` 新增设置注册表（键、分组、类型、默认值、生效方式 Hot/Restart/ReadOnly、校验函数，敏感项标记），验证：表驱动单元测试覆盖每个键的合法/非法值（正整数、枚举、布尔、`HTTP_ADDR`、`SESSION_SECRET` 长度）
- [x] 1.2 改造 `Load()` 的加载顺序为 环境变量 > 覆盖文件 `settings.<APP_ENV>.json` > `.env.<APP_ENV>` > 默认值，并记录每个键的来源与启动快照，验证：单元测试覆盖四层优先级、覆盖文件不存在、覆盖文件非法 JSON 报错
- [x] 1.3 实现覆盖文件原子写入（合并、0600、临时文件 + fsync + rename、进程内互斥），验证：单元测试覆盖合并保留未改键、目录不可写返回错误且原文件不变、并发保存不丢更新
- [x] 1.4 新增脱敏函数（`DATABASE_URL`：密码 `******`、host 首尾各 2 字符中间 `***`；`SESSION_SECRET`：首尾各 2 字符中间 `****`；短值与解析失败的退化规则），验证：表驱动单元测试覆盖 spec 中的示例、短 host、无密码连接串、非法 URL
- [x] 1.5 `.gitignore` 增加 `apps/server/env/settings.*.json`，验证：`git check-ignore` 命中该路径

## 2. 运行时可变参数（后端）

- [x] 2.1 `logger.Init` 改用可变 `slog.LevelVar` 并导出设置函数，验证：单元测试切换级别后 debug 日志从不输出变为输出
- [x] 2.2 新增并发安全的 `RuntimeSettings`（会话 TTL、请求体上限、日志保留天数），`authHandler`、`gatewayHandler`、`PartitionJob` 改为每次动态读取，验证：现有相关测试通过，并新增测试证明修改后新值被下一次调用使用、旧会话有效期不变
- [x] 2.3 `cmd/hub/main.go` 与 `router.Deps` 装配 `RuntimeSettings`，保持无覆盖文件时行为与现状一致，验证：`go build ./...` 与 `go vet ./...` 通过

## 3. 设置用例与 API

- [x] 3.1 定义 `port.SettingsStore` 与 `usecase/admin.SettingsUsecase`：查询（含来源、生效方式、敏感项脱敏回显、待重启对比）、更新（整体校验、只读/环境变量锁定拒绝、敏感项未改动的脱敏值不覆盖、残缺占位值拒绝、先落盘后热更新、审计日志不含敏感值），验证：用例单元测试覆盖 spec 中全部更新场景，包含 `DATABASE_URL` 连通性失败（使用可注入的 ping 函数）
- [x] 3.2 新增 `adapter/http/settings.go`（GET/PUT `/api/admin/settings`，DTO 与 swagger 注解，错误码 400/409/500），在 `router.go` 的会话组下注册，验证：handler 测试覆盖未登录 401、校验失败 400、锁定 409、成功 200 且响应中敏感项为脱敏值、不含密码与完整密钥
- [x] 3.3 执行 `make swag` 更新 `docs/*`，验证：`swagger.json` 含 `/api/admin/settings` 两个操作

## 4. 前端页面

- [x] 4.1 执行 `make gen-client` 更新 `apps/web/src/api` 类型并新增 `settingsApi`，验证：`pnpm --filter @aione/web build`（含类型检查）通过
- [x] 4.2 新增 `features/settings`（分组表单、生效方式与来源徽标、敏感项展示脱敏值、点击“修改”后输入完整新值、环境变量锁定/只读禁用、待重启告警条、仅提交修改项），验证：页面在本地手动操作覆盖保存成功、校验错误提示、锁定项禁用、待重启提示
- [x] 4.3 新增路由 `/settings` 并在 `sidebar-data.ts` 的“平台管理”下加入“系统设置”入口，重新生成 `routeTree.gen.ts`，验证：侧边栏可进入页面，未登录访问跳转登录页
- [x] 4.4 运行前端 lint 与 knip，验证：无新增告警

## 5. 部署与文档

- [x] 5.1 Dockerfile 对 `/app/env` 授予 `app` 用户写权限，`apps/server/env/.env.example` 增加覆盖文件优先级说明，`docs/deploy.md` 补充可写卷/属主要求、覆盖文件位置与回滚方式，验证：`docker build` 后容器内以 `app` 用户可在 `/app/env` 创建文件
- [ ] 5.2 端到端手工验证（本地 `local-dev`）：修改 `LOG_LEVEL` 即时生效；修改 `DB_MAX_CONNS` 出现待重启提示，重启后生效值更新且提示消失；环境变量设置 `LOG_LEVEL` 后页面锁定；删除覆盖文件后回到 `.env` 的值
