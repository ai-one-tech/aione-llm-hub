-- MCP 令牌密文（AES-GCM），用于令牌所属用户/超级管理员再次查看；升级前创建的令牌为 NULL（无法再次查看）
ALTER TABLE mcp_token ADD COLUMN token_enc TEXT;
