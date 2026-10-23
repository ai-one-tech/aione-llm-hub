// 由后端 swag 生成的 Swagger 2.0 生成 TypeScript 类型：
//   apps/server/docs/swagger.json --swagger2openapi--> OpenAPI 3 --openapi-typescript--> src/api/schema.d.ts
// 先在仓库根执行 `make swag` 刷新 swagger.json。
import { execFileSync } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const swagger = path.resolve(root, '../server/docs/swagger.json')
const cacheDir = path.join(root, 'node_modules/.cache')
const openapi = path.join(cacheDir, 'openapi3.json')
const out = path.join(root, 'src/api/schema.d.ts')
const bin = (name) => path.join(root, 'node_modules/.bin', process.platform === 'win32' ? `${name}.cmd` : name)

mkdirSync(cacheDir, { recursive: true })
execFileSync(bin('swagger2openapi'), [swagger, '-o', openapi], { stdio: 'inherit', cwd: root })
execFileSync(bin('openapi-typescript'), [openapi, '-o', out], { stdio: 'inherit', cwd: root })
