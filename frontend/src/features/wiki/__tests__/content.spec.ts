import { describe, expect, it } from 'vitest'
import {
  searchWikiArticles,
  validateWikiArticles,
  wikiArticlePath,
  wikiArticles,
  type WikiArticle,
} from '../content'

describe('Wiki content registry', () => {
  it('contains only valid unique articles', () => {
    expect(validateWikiArticles(wikiArticles)).toEqual([])
    expect(new Set(wikiArticles.map(wikiArticlePath)).size).toBe(wikiArticles.length)
  })

  it('ranks title matches before body-only matches', () => {
    const results = searchWikiArticles('CC Switch')
    expect(results[0]?.slug).toBe('cc-switch')
  })

  it('finds articles by status-code tags', () => {
    expect(searchWikiArticles('429').map((article) => article.slug)).toContain('request-errors')
  })

  it('finds the daily-use guide by recharge and channel status terms', () => {
    expect(searchWikiArticles('充值 渠道状态').map((article) => article.slug)).toContain('daily-use')
  })

  it('finds the direct-routing guide by proxy client and direct-route terms', () => {
    expect(searchWikiArticles('Shadowrocket DIRECT').map((article) => article.slug)).toContain('proxy-direct-routing')
  })

  it('finds the new remote assistance guide without listing the retired client', () => {
    for (const term of ['ToDesk Lite', '精简版', '被控端', '远程控制']) {
      expect(searchWikiArticles(term)[0]?.slug).toBe('todesk')
    }
    expect(searchWikiArticles('RustDesk')).toEqual([])
  })

  it('rejects duplicate paths and incomplete verified metadata', () => {
    const duplicate = { ...wikiArticles[0], lastVerified: null } as WikiArticle
    expect(validateWikiArticles([wikiArticles[0], duplicate])).toEqual([
      `Duplicate Wiki path: ${wikiArticlePath(duplicate)}`,
      `Verified Wiki article is missing lastVerified: ${wikiArticlePath(duplicate)}`,
    ])
  })
})
