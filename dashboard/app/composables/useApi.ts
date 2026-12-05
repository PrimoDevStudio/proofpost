export class ApiError extends Error {
  constructor(public status: number, message: string, public fields: Record<string, string> = {}) {
    super(message)
  }
}

async function request<T>(method: string, path: string, body?: unknown, opts: { auth?: boolean } = {}): Promise<T> {
  const isForm = body instanceof FormData
  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: isForm || body === undefined ? {} : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : isForm ? body : JSON.stringify(body),
  })
  if (res.status === 401 && opts.auth !== false) {
    await navigateTo('/login')
    throw new ApiError(401, 'Log in to continue.')
  }
  if (res.status === 204) return undefined as T
  const text = await res.text()
  let data: any
  try { data = text ? JSON.parse(text) : undefined } catch { data = undefined }
  if (!res.ok) throw new ApiError(res.status, data?.error || res.statusText, data?.fields || {})
  return data as T
}

export function useApi() {
  return {
    get: <T>(p: string, opts?: { auth?: boolean }) => request<T>('GET', p, undefined, opts),
    post: <T>(p: string, b?: unknown, opts?: { auth?: boolean }) => request<T>('POST', p, b ?? {}, opts),
    put: <T>(p: string, b: unknown) => request<T>('PUT', p, b),
    patch: <T>(p: string, b: unknown) => request<T>('PATCH', p, b),
    del: (p: string) => request<void>('DELETE', p),
  }
}

export interface Space {
  id: number
  slug: string
  name: string
  location: string
  brandColor: string
  accent: string
  heading: string
  intro: string
  prompt: string
  locationLabel: string
  allowVideo: boolean
  maxVideoSeconds: number
  thankYou: string
  newCount: number
}

export interface Testimonial {
  id: number
  spaceId: number
  requestId: number | null
  requestLabel: string
  status: 'new' | 'approved' | 'hidden'
  kind: 'text' | 'video'
  rating: number
  body: string
  authorName: string
  authorLocation: string
  authorEmail?: string
  consentText: string
  consentAt: string
  source: 'form' | 'csv'
  videoFile?: string
  posterFile?: string
  videoSeconds: number
  videoState?: 'processing' | 'ready' | 'failed'
  featured: boolean
  tags: string[]
  createdAt: string
  reviewedAt: string | null
  widgets: number[]
}

export interface WidgetSettings {
  heading: string
  eyebrow: string
  showAverage: boolean
  showRating: boolean
  maxColumns: number
  limit: number
  background: string
  card: string
  text: string
  muted: string
  highlights: string[]
  radius: number
  font: 'system' | 'serif' | 'inherit'
}

export interface Widget {
  id: number
  spaceId: number
  token: string
  name: string
  kind: 'wall' | 'carousel' | 'card'
  autoAdd: boolean
  settings: WidgetSettings
  items: number
  createdAt: string
}

export interface CollectionRequest {
  id: number
  code: string
  label: string
  heading: string
  views: number
  submissions: number
  createdAt: string
}

export interface Counts { new: number; approved: number; hidden: number }
