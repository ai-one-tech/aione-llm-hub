/// <reference types="vitest/config" />
import path from 'path'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'
import { playwright } from '@vitest/browser-playwright'
import { codeInspectorPlugin } from 'code-inspector-plugin'

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    // 仅开发环境生效；默认行为为复制代码路径，而不是跳转到编辑器
    codeInspectorPlugin({
      bundler: 'vite',
      // 显式指定浮层组件注入入口：自动识别会把"第一个被转换的文件"当入口，
      // 路由懒加载下可能落到某个页面组件上，导致快捷键监听根本没加载
      injectTo: [path.resolve(import.meta.dirname, './src/main.tsx')],
      behavior: {
        copy: true,
        locate: false,
        defaultAction: 'copy',
      },
    }),
    tanstackRouter({
      target: 'react',
      autoCodeSplitting: true,
    }),
    react(),
    tailwindcss(),
  ],
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, './src'),
    },
  },
  // 开发环境代理配置，解决CORS问题
  server: {
    host: '0.0.0.0',
    port: 40002,
    strictPort: true,
    allowedHosts: true,
    proxy: {
      // 以 ^ 开头视为正则：避免 /api-keys 这类前端路由被前缀匹配后误转发到后端
      '^/api(/|$)': {
        target: 'http://127.0.0.1:40001',
        changeOrigin: true,
        secure: false,
      },
      // 公开使用说明（Markdown），无需登录
      '^/docs/usage\\.md$': {
        target: 'http://127.0.0.1:40001',
        changeOrigin: true,
        secure: false,
      },
      // OpenAI 兼容 / 自有调用入口，便于本地联调
      // MCP 管理端点
      '^/mcp$': {
        target: 'http://127.0.0.1:40001',
        changeOrigin: true,
        secure: false,
      },
      '^/v1(/|$)': {
        target: 'http://127.0.0.1:40001',
        changeOrigin: true,
        secure: false,
      },
    },
  },
  preview: {
    allowedHosts: true,
  },
  test: {
    silent: 'passed-only',
    unstubEnvs: true,
    browser: {
      enabled: true,
      provider: playwright(),
      instances: [{ browser: 'chromium' }],
    },
    coverage: {
      // include: ['src/**/*.{js,jsx,ts,tsx}'], // Uncomment to expand the report to all src/**/* so untested modules appear as 0% coverage.
      exclude: [
        'src/components/ui/**',
        'src/assets/**',
        'src/tanstack-table.d.ts',
        'src/routeTree.gen.ts',
        'src/test-utils/**',
        'src/routes/**',
      ],
    },
  },
})
