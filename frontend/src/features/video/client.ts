import { validModel, type VideoModel } from './pricing'

export class VideoPriceChanged extends Error {}
export interface Submission { uuid: string; body: string; expected: string }

export interface Job {
  id: string
  status: 'queued' | 'in_progress' | 'completed' | 'failed' | 'unknown'
  cost: number
  model: string
  expires_at?: string | number
  url?: string
}

export function validId(id: unknown): id is string {
  return typeof id === 'string' && /^vid_[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(id)
}

export function mediaPath(id: string, path: unknown, viaKey = false): path is string {
  return validId(id) &&
    path === (viaKey ? '/v1/videos/' : '/api/v1/video/tasks/') + id + '/content'
}

export function serialize(model: VideoModel, text: string, seconds: number, ratio: string, resolution: string, image: string) {
  const base = { model: model.model, ratio, resolution }
  if (model.format === 'prompt') {
    return { ...base, prompt: text, duration: String(seconds), ...(image ? { ref_images: [image] } : {}) }
  }
  const content = [{ type: 'text', text }, ...(image ? [{ type: 'image_url', image_url: { url: image } }] : [])]
  return { ...base, content, seconds }
}

// This endpoint uses the selected API key, never the console login or its retry interceptors.
export function videoClient(key: string) {
  async function request(path: string, signal: AbortSignal, post?: Submission) {
    const response = await fetch('/v1/videos' + path, {
      method: post ? 'POST' : 'GET', signal, mode: 'same-origin', credentials: 'omit',
      redirect: 'error', cache: 'no-store', referrerPolicy: 'no-referrer',
      headers: {
        Authorization: 'Bearer ' + key,
        ...(post ? { 'Content-Type': 'application/json', 'Idempotency-Key': post.uuid, 'X-Video-Expected-Cost': post.expected } : {})
      },
      body: post?.body
    })
    if (post && response.status === 412 && (await response.json())?.error?.code === 'video_price_changed') {
      throw new VideoPriceChanged()
    }
    if (!response.ok) throw new Error('Video request failed')
    return response.json()
  }

  return {
    async catalog(signal: AbortSignal): Promise<VideoModel[]> {
      const data = (await request('/models', signal))?.data
      const models = Array.isArray(data) ? data.filter(m => m && typeof m === 'object' && !('variants' in m) && m.available !== false && (!m?.media_type || m.media_type === 'video')) : null
      if (!Array.isArray(models) || !models.every(validModel) ||
        new Set(models.map(m => m.model)).size !== models.length) throw new Error('Invalid catalog')
      return models.map(({ model, format, unit, prices }) => ({ model, format, unit, prices }))
    },
    async job(signal: AbortSignal, input: string | Submission): Promise<Job> {
      const lookup = typeof input === 'string'
      if (lookup && (!validId(input) || input.includes(key))) throw new Error('Invalid task ID')
      const job = lookup ? await request('/' + input, signal) : await request('', signal, input)
      if (!validId(job?.id) || job.id.includes(key) || (lookup && job.id !== input) || !Number.isFinite(job.cost) || job.cost < 0 ||
        typeof job.model !== 'string' || !['queued', 'in_progress', 'completed', 'failed', 'unknown'].includes(job.status)) {
        throw new Error('Invalid job')
      }
      const { id, status, model, cost, url, expires_at } = job
      const allowed = mediaPath(id, url, true)
      return { id, status, model, cost, expires_at, url: status === 'completed' && allowed && !url.includes(key) ? url : undefined }
    }
  }
}

// Only opaque references survive a dialog close. Never persist prompts, links or credentials.
const fallback = new Map<string, string>()
export function lastSubmission(user: number, key: number, kind = 'video') {
  const scope = kind + ':' + user + (kind === 'image' ? '' : ':' + key)
  return {
    read() {
      try { return sessionStorage.getItem(scope) || '' } catch { return fallback.get(scope) || '' }
    },
    save(reference: string) {
      fallback.set(scope, reference)
      try {
        if (reference) sessionStorage.setItem(scope, reference)
        else sessionStorage.removeItem(scope)
      } catch { /* Memory only when storage is unavailable. */ }
    }
  }
}
