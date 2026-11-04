// 供应商与模型按工作空间隔离：key 含工作空间 ID，切换后自动重新请求。
export const providersKey = (ws: number | null) => ['providers', ws] as const
export const modelsKey = (ws: number | null) => ['models', ws] as const
