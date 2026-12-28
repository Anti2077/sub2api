import { describe, expect, it } from 'vitest'
import type { ApiKey, Group } from '@/types'
import { buildAdapter, readAdapter } from '../adapter'
import { credits, supportsVideo, validRates } from '../pricing'

const group = { id: 1, platform: 'openai', subscription_type: 'standard' } as Group
const base = 'https://video.example/v1'
const model = { model: 'clip', format: 'prompt', unit: 'request', prices: { default: 1 }, costs: { default: 0.1 } }
const draft = () => readAdapter({ enabled: true, models: [model] })

describe('video configuration', () => {
  it('leaves untouched accounts alone', () => {
    expect(buildAdapter(readAdapter(), '', [], [])).toEqual({})
  })
  it.each(['', '0', '-1', 'NaN', 'Infinity', '0.000000001', '1e3', '9007199254740993'])('rejects invalid amounts %s', input => {
    const d = draft()
    d.models[0].rows[0].cost = input
    expect(buildAdapter(d, base, [1], [group])).toMatchObject({ error: 'amount' })
  })
  it('validates group, URL, model uniqueness and tiers', () => {
    const d = draft()
    expect(buildAdapter(d, 'http://example.org', [1], [group])).toMatchObject({ error: 'base' })
    expect(buildAdapter(d, base, [1, 2], [group])).toMatchObject({ error: 'group' })
    d.models.push(draft().models[0])
    expect(buildAdapter(d, base, [1], [group])).toMatchObject({ error: 'unique', index: 1 })
    d.models.pop()
    d.models[0].tiered = true
    expect(buildAdapter(d, base, [1], [group])).toMatchObject({ error: 'tiers' })
    expect(validRates({ default: 1, '480p': 2 })).toBe(false)
    expect(validRates({ '720p': 1 }, { '480p': 1 })).toBe(false)
  })
  it('calculates decimal credits without binary rounding', () => {
    expect(credits(0.1, 3)).toBe('0.3')
    expect(credits(1e-8, 60)).toBe('0.0000006')
    expect(credits(2.5, 4)).toBe('10')
  })
  it('excludes inactive, composite, subscription and non-OpenAI keys', () => {
    const key = { key: 'example', group_id: 1, status: 'active' } as ApiKey
    expect(supportsVideo(key, [group])).toBe(true)
    expect(supportsVideo({ ...key, status: 'expired' }, [group])).toBe(false)
    expect(supportsVideo({ ...key, group_ids: [1, 2] }, [group])).toBe(false)
    expect(supportsVideo(key, [{ ...group, subscription_type: 'subscription' }])).toBe(false)
    expect(supportsVideo(key, [{ ...group, platform: 'anthropic' }])).toBe(false)
  })
})
