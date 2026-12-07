/** 客户端接入配置片段：endpoint 为 MCP 端点完整 URL。 */
export function mcpEndpoint(origin: string): string {
  return `${origin.replace(/\/$/, '')}/mcp`
}

export function claudeCodeCommand(endpoint: string, token: string): string {
  return `claude mcp add --transport http llm-hub ${endpoint} --header "Authorization: Bearer ${token}"`
}

export function jsonConfig(endpoint: string, token: string): string {
  return JSON.stringify(
    { mcpServers: { 'llm-hub': { type: 'http', url: endpoint, headers: { Authorization: `Bearer ${token}` } } } },
    null,
    2,
  )
}
