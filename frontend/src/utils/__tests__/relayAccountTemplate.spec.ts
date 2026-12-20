import { describe, expect, it } from 'vitest'
import { connectionTemplateTags, isRelayEndpoint } from '../relayAccountTemplate'
describe('relay template boundaries', () => {
  it('detects only custom API-key endpoints and respects official-domain boundaries', () => {
    for (const url of ['https://api.openai.com/v1', 'https://API.OPENAI.COM.:443/v1', 'https://api.typesafe.ai', 'https://us-east-1.api.x.ai', 'https://generativelanguage.googleapis.com', '', 'broken', 'file:///a', 'https://user:pass@relay.example']) expect(isRelayEndpoint('openai', 'apikey', url)).toBe(false)
    expect(isRelayEndpoint('openai', 'apikey', 'https://openai.com.relay.example/v1')).toBe(true)
    expect(isRelayEndpoint('openai', 'oauth', 'https://relay.example')).toBe(false)
    expect(isRelayEndpoint('typesafe', 'apikey', 'https://relay.example')).toBe(false)
  })
  it('creates labels only from explicit provider and usage values', () => {
    expect(connectionTemplateTags(' Biubiu ', ' GPT文本 ')).toEqual(['供应商：Biubiu', '用途：GPT文本'])
    expect(connectionTemplateTags('', '')).toEqual([])
  })
})
