const officialRoots = ['anthropic.com', 'googleapis.com', 'x.ai', 'grok.com', 'openai.com', 'ollama.com', 'moonshot.cn', 'kimi.com', 'bigmodel.cn', 'deepseek.com', 'opencode.ai', 'typesafe.ai', 'commandcode.ai', 'cline.bot', 'moonshot.ai', 'z.ai', 'minimax.io', 'minimaxi.com', 'minimax.com', 'minimax.chat', 'azure.com', 'azure-api.net']
export function isRelayEndpoint(platform: string, type: string, baseURL: string): boolean {
  if (type !== 'apikey' || platform === 'typesafe') return false
  try {
    const url = new URL(baseURL.trim())
    const host = url.hostname.toLowerCase().replace(/\.$/, '')
    return ['https:', 'http:'].includes(url.protocol) && !url.username && !url.password && !!host && !officialRoots.some(root => host === root || host.endsWith(`.${root}`))
  } catch { return false }
}
export function connectionTemplateTags(provider: string, usage: string, relay = false): string[] {
  return [...(relay ? ['中转'] : []), provider.trim() ? `上游:${provider.trim()}` : '', usage.trim() ? `用途:${usage.trim()}` : ''].filter(Boolean)
}
