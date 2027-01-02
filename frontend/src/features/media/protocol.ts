import type { ImageOffer, Media } from './catalog'
import type { ApiKey } from '@/types'

export interface Submission { uuid: string; body: string; expected: string }

// The gateway contract is shared by the API example, key check and purchase.
export const endpoints = {
  image: { models: '/v1/images/models', create: '/v1/images/generations', expected: 'X-Image-Expected-Cost', id: 'X-Image-Request-Id' },
  video: { models: '/v1/videos/models', create: '/v1/videos', expected: 'X-Video-Expected-Cost', id: 'Idempotency-Key' }
}

export function imageExample(o: ImageOffer, size: string, prompt: string) {
  const quality = o.qualities?.[0]
  return { model: o.model, prompt, size, ...(quality ? { quality } : {}),
    ...(o.max_images ? { n: 1, response_format: 'b64_json' } : {}) }
}

export function activeMediaKey(key: ApiKey) {
  return !!key.key && key.status === 'active' && !!key.group_id &&
    (!key.group || (key.group.id === key.group_id && key.group.available !== false && key.group.status !== 'inactive')) &&
    (!key.group_ids?.length || (key.group_ids.length === 1 && key.group_ids[0] === key.group_id)) &&
    (!key.expires_at || Date.parse(key.expires_at) > Date.now()) && (!key.quota || key.quota_used < key.quota)
}

export function mediaRequest(kind: Media, key: string, signal: AbortSignal, post?: Submission) {
  const api = endpoints[kind]
  return fetch(post ? api.create : api.models, {
    method: post ? 'POST' : 'GET', signal, mode: 'same-origin', credentials: 'omit',
    redirect: 'error', cache: 'no-store', referrerPolicy: 'no-referrer',
    headers: { Authorization: 'Bearer ' + key, ...(post ? { 'Content-Type': 'application/json',
      [api.id]: post.uuid, [api.expected]: post.expected } : {}) }, body: post?.body
  })
}
