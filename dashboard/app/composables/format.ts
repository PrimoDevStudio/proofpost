export function ago(iso: string): string {
  const then = new Date(iso)
  const mins = Math.round((Date.now() - then.getTime()) / 60000)
  if (mins < 1) return 'Just now'
  if (mins < 60) return `${mins} min ago`
  const hours = Math.round(mins / 60)
  if (hours < 24 && then.getDate() === new Date().getDate()) return `${hours} h ago`
  const days = Math.floor((Date.now() - then.getTime()) / 86400000)
  if (days < 2) return 'Yesterday'
  if (days < 7) return then.toLocaleDateString(undefined, { weekday: 'short' })
  return then.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: then.getFullYear() === new Date().getFullYear() ? undefined : 'numeric' })
}

export function when(iso: string): string {
  const d = new Date(iso)
  const today = new Date()
  const time = d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
  if (d.toDateString() === today.toDateString()) return `today at ${time}`
  return `${d.toLocaleDateString(undefined, { day: 'numeric', month: 'long', year: 'numeric' })} at ${time}`
}

export function clock(seconds: number): string {
  const m = Math.floor(seconds / 60)
  const s = seconds % 60
  return `${m}:${s < 10 ? '0' : ''}${s}`
}

export function summary(t: { rating: number; kind: string; videoSeconds: number; authorLocation: string; source: string }): string {
  const parts: string[] = []
  if (t.rating) parts.push(`${t.rating} of 5`)
  parts.push(t.kind === 'video' ? `video ${clock(t.videoSeconds)}` : 'text')
  if (t.authorLocation) parts.push(t.authorLocation)
  if (t.source === 'csv') parts.push('imported')
  return parts.join(', ')
}
