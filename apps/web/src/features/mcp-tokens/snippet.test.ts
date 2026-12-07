import { describe, expect, it } from 'vitest'
import { claudeCodeCommand, jsonConfig, mcpEndpoint } from './snippet'

describe('MCP 接入片段', () => {
  it('端点去掉多余斜杠', () => {
    expect(mcpEndpoint('http://hub.local:40001/')).toBe('http://hub.local:40001/mcp')
  })
  it('命令与 JSON 带上令牌与端点', () => {
    const ep = mcpEndpoint('https://hub.example.com')
    expect(claudeCodeCommand(ep, 'mcp_abc')).toContain('https://hub.example.com/mcp')
    expect(claudeCodeCommand(ep, 'mcp_abc')).toContain('Bearer mcp_abc')
    const cfg = JSON.parse(jsonConfig(ep, 'mcp_abc'))
    expect(cfg.mcpServers['llm-hub'].headers.Authorization).toBe('Bearer mcp_abc')
  })
})
