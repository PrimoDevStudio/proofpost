<script setup lang="ts">
import type { Counts, Testimonial, Widget } from '~/composables/useApi'

useHead({ title: 'Inbox' })

const api = useApi()
const { space, replace } = useSpace()

const status = ref<'new' | 'approved' | 'hidden'>('new')
const query = ref('')
const items = ref<Testimonial[]>([])
const counts = ref<Counts>({ new: 0, approved: 0, hidden: 0 })
const widgets = ref<Widget[]>([])
const selectedId = ref<number | null>(null)
const loading = ref(true)
const error = ref('')
const newTag = ref('')
const confirmDelete = ref(false)
const hasMore = ref(false)
const PAGE = 50

const selected = computed(() => items.value.find(t => t.id === selectedId.value) || null)
const tabs = [
  { key: 'new', label: 'New' },
  { key: 'approved', label: 'Approved' },
  { key: 'hidden', label: 'Hidden' },
] as const

async function load(keepSelection = false) {
  if (!space.value) return
  loading.value = true
  try {
    const params = new URLSearchParams({ status: status.value })
    if (query.value.trim()) params.set('q', query.value.trim())
    params.set('limit', String(PAGE))
    const res = await api.get<{ items: Testimonial[]; counts: Counts }>(`/api/spaces/${space.value.id}/testimonials?${params}`)
    items.value = res.items
    hasMore.value = res.items.length === PAGE
    counts.value = res.counts
    replace({ ...space.value, newCount: res.counts.new })
    if (!keepSelection || !items.value.some(t => t.id === selectedId.value)) {
      selectedId.value = items.value[0]?.id ?? null
    }
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

async function more() {
  const params = new URLSearchParams({ status: status.value, limit: String(PAGE), offset: String(items.value.length) })
  if (query.value.trim()) params.set('q', query.value.trim())
  const res = await api.get<{ items: Testimonial[] }>(`/api/spaces/${space.value!.id}/testimonials?${params}`)
  items.value.push(...res.items.filter(t => !items.value.some(i => i.id === t.id)))
  hasMore.value = res.items.length === PAGE
}

// A new video is converted in the background; check back until it is ready.
let poll: ReturnType<typeof setTimeout> | undefined
watch(() => selected.value?.videoState, (state) => {
  clearTimeout(poll)
  if (state !== 'processing') return
  const id = selected.value!.id
  poll = setTimeout(async function check() {
    const t = await api.get<Testimonial>(`/api/testimonials/${id}`)
    put(t)
    if (t.videoState === 'processing' && selectedId.value === id) poll = setTimeout(check, 3000)
  }, 3000)
})
onBeforeUnmount(() => clearTimeout(poll))

onMounted(async () => {
  widgets.value = await api.get<Widget[]>(`/api/spaces/${space.value!.id}/widgets`)
  await load()
})

watch(status, () => load())
let searchTimer: ReturnType<typeof setTimeout>
watch(query, () => {
  clearTimeout(searchTimer)
  searchTimer = setTimeout(() => load(), 250)
})
watch(selectedId, () => { confirmDelete.value = false; newTag.value = '' })

function put(updated: Testimonial) {
  items.value = items.value.map(t => (t.id === updated.id ? updated : t))
}

async function setStatus(next: Testimonial['status']) {
  const t = selected.value
  if (!t) return
  const index = items.value.findIndex(i => i.id === t.id)
  const updated = await api.post<Testimonial>(`/api/testimonials/${t.id}/status`, { status: next })
  counts.value[t.status]--
  counts.value[next]++
  replace({ ...space.value!, newCount: counts.value.new })
  // It leaves this list; move on to the next one so reviewing a batch is quick.
  items.value = items.value.filter(i => i.id !== t.id)
  selectedId.value = items.value[Math.min(index, items.value.length - 1)]?.id ?? null
  lastAction.value = { id: updated.id, from: t.status, name: t.authorName, to: next }
}

const lastAction = ref<{ id: number; from: Testimonial['status']; to: Testimonial['status']; name: string } | null>(null)

async function undo() {
  const a = lastAction.value
  if (!a) return
  await api.post(`/api/testimonials/${a.id}/status`, { status: a.from })
  lastAction.value = null
  await load()
  selectedId.value = a.id
}

async function patch(body: Partial<{ featured: boolean; tags: string[]; widgets: number[] }>) {
  if (!selected.value) return
  put(await api.patch<Testimonial>(`/api/testimonials/${selected.value.id}`, body))
}

function toggleWidget(id: number, on: boolean) {
  const current = new Set(selected.value!.widgets)
  on ? current.add(id) : current.delete(id)
  patch({ widgets: [...current] })
}

function addTag() {
  const tag = newTag.value.trim()
  if (!tag || !selected.value) return
  patch({ tags: [...selected.value.tags, tag] })
  newTag.value = ''
}

function removeTag(tag: string) {
  patch({ tags: selected.value!.tags.filter(t => t !== tag) })
}

async function remove() {
  const t = selected.value!
  await api.del(`/api/testimonials/${t.id}`)
  counts.value[t.status]--
  items.value = items.value.filter(i => i.id !== t.id)
  selectedId.value = items.value[0]?.id ?? null
}

function origin(t: Testimonial) {
  if (t.source === 'csv') return `Imported from a CSV file, dated ${when(t.createdAt).replace(/ at .*/, '')}`
  const via = t.requestLabel ? `from the ${t.requestLabel.toLowerCase()} request link` : 'from the collection page'
  return `Sent ${when(t.createdAt)} ${via}`
}

function onKey(e: KeyboardEvent) {
  if (!selected.value || (e.target as HTMLElement).closest('input, textarea, select')) return
  if (e.key === 'a' && selected.value.status !== 'approved') setStatus('approved')
  if (e.key === 'h' && selected.value.status !== 'hidden') setStatus('hidden')
  if (e.key === 'j' || e.key === 'k') {
    const i = items.value.findIndex(t => t.id === selectedId.value)
    const next = items.value[i + (e.key === 'j' ? 1 : -1)]
    if (next) selectedId.value = next.id
  }
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <div class="inbox">
    <section class="list" aria-label="Testimonials">
      <div class="filters">
        <div class="chips" role="tablist">
          <button v-for="t in tabs" :key="t.key" type="button" role="tab" class="chip" :class="{ on: status === t.key }"
            :aria-selected="status === t.key" @click="status = t.key">
            {{ t.label }} {{ counts[t.key] }}
          </button>
        </div>
        <input v-model="query" class="input search" type="search" placeholder="Search names and text" aria-label="Search">
      </div>

      <p v-if="lastAction" class="undo" role="status">
        {{ lastAction.name }} {{ lastAction.to === 'approved' ? 'approved' : lastAction.to === 'hidden' ? 'hidden' : 'moved to new' }}.
        <button class="link" type="button" @click="undo">Undo</button>
      </p>

      <div v-if="!loading && !items.length" class="empty">
        <template v-if="query">Nothing matches "{{ query }}".</template>
        <template v-else-if="status === 'new'">
          You are all caught up.
          <NuxtLink to="/requests" class="btn small">Send a request</NuxtLink>
        </template>
        <template v-else>Nothing here yet.</template>
      </div>

      <button v-for="t in items" :key="t.id" type="button" class="row" :class="{ on: t.id === selectedId }" @click="selectedId = t.id">
        <span class="row-top"><b>{{ t.authorName }}</b><span class="muted small">{{ ago(t.createdAt) }}</span></span>
        <span class="muted small">{{ summary(t) }}</span>
        <span class="excerpt">
          <template v-if="t.kind === 'video'">Video testimonial{{ t.body ? `: ${t.body}` : '' }}</template>
          <template v-else>{{ t.body }}</template>
        </span>
      </button>
      <button v-if="hasMore" class="btn small more" type="button" @click="more">Show more</button>
    </section>

    <section v-if="selected" class="detail" aria-label="Selected testimonial">
      <div class="detail-head">
        <div>
          <h1>{{ selected.authorName }}<template v-if="selected.authorLocation">, {{ selected.authorLocation }}</template></h1>
          <p class="muted">{{ origin(selected) }}</p>
        </div>
        <div class="actions">
          <button v-if="selected.status !== 'hidden'" class="btn" type="button" @click="setStatus('hidden')">Hide</button>
          <button v-if="selected.status === 'hidden'" class="btn" type="button" @click="setStatus('new')">Move to new</button>
          <button v-if="selected.status !== 'approved'" class="btn primary" type="button" @click="setStatus('approved')">Approve</button>
        </div>
      </div>

      <div v-if="selected.kind === 'video'" class="video">
        <video v-if="selected.videoState !== 'processing'" :key="selected.videoFile" :src="`/media/${selected.videoFile}`"
          :poster="selected.posterFile ? `/media/${selected.posterFile}` : undefined" controls playsinline preload="metadata" />
        <div v-else class="processing">Converting the video so it plays everywhere. This takes a few seconds.</div>
        <p v-if="selected.videoState === 'failed'" class="notice bad">The video could not be converted, so it will not show in widgets. The original is above.</p>
      </div>
      <blockquote v-if="selected.body" class="quote" :class="{ caption: selected.kind === 'video' }">{{ selected.body }}</blockquote>

      <div class="stats">
        <div class="stat"><div class="k">Rating</div><div class="v">{{ selected.rating ? `${selected.rating} of 5` : 'No rating' }}</div></div>
        <div class="stat consent">
          <div class="k">Consent</div>
          <div class="v">{{ selected.consentText }}</div>
        </div>
        <div class="stat">
          <div class="k">Contact</div>
          <div class="v">{{ selected.authorEmail || 'Not given' }}</div>
        </div>
      </div>

      <div class="group">
        <span class="label">Tags</span>
        <div class="tags">
          <span v-for="tag in selected.tags" :key="tag" class="tag">{{ tag }}<button type="button" :aria-label="`Remove ${tag}`" @click="removeTag(tag)">×</button></span>
          <form class="tag-form" @submit.prevent="addTag">
            <input v-model="newTag" class="input small-input" placeholder="Add a tag" aria-label="Add a tag">
          </form>
        </div>
      </div>

      <div class="group">
        <span class="label">Show in widgets</span>
        <p v-if="selected.status !== 'approved'" class="muted small">Widgets only show approved testimonials.</p>
        <label v-for="w in widgets" :key="w.id" class="check">
          <input type="checkbox" :checked="selected.widgets.includes(w.id)" @change="toggleWidget(w.id, ($event.target as HTMLInputElement).checked)">
          {{ w.name }}
        </label>
        <p v-if="!widgets.length" class="muted small"><NuxtLink to="/widgets" class="link">Create a widget</NuxtLink> to show testimonials on your site.</p>
        <label class="check">
          <input type="checkbox" :checked="selected.featured" @change="patch({ featured: ($event.target as HTMLInputElement).checked })">
          Feature it: show first, larger
        </label>
      </div>

      <div class="danger">
        <template v-if="!confirmDelete">
          <button class="link muted" type="button" @click="confirmDelete = true">Delete permanently</button>
        </template>
        <template v-else>
          <span>Delete this testimonial and any video? This cannot be undone.</span>
          <button class="btn small danger" type="button" @click="remove">Delete</button>
          <button class="btn small" type="button" @click="confirmDelete = false">Keep</button>
        </template>
      </div>
      <p class="muted small keys">Shortcuts: A approve, H hide, J and K move through the list.</p>
    </section>
  </div>
</template>

<style scoped>
.inbox { flex: 1; display: flex; flex-wrap: wrap; min-height: calc(100vh - 59px); }
.list { flex: 1 1 360px; max-width: 460px; border-right: 1px solid var(--line); background: #fff; display: flex; flex-direction: column; }
.filters { padding: 18px 20px 12px; display: flex; flex-direction: column; gap: 10px; }
.chips { display: flex; gap: 6px; flex-wrap: wrap; }
.search { height: 36px; }
.undo { margin: 0 20px 10px; padding: 9px 12px; border-radius: 8px; background: var(--line-soft); display: flex; gap: 8px; }
.row { all: unset; display: flex; flex-direction: column; gap: 6px; padding: 14px 20px; border-top: 1px solid var(--line-soft); cursor: pointer; }
.row:hover { background: #fcfbf9; }
.row.on { background: var(--accent-soft); }
.row:focus-visible { outline: 2px solid var(--ink); outline-offset: -2px; }
.row-top { display: flex; justify-content: space-between; gap: 8px; }
.excerpt { color: var(--body); line-height: 1.45; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.more { margin: 14px 20px; align-self: flex-start; }
.detail { flex: 999 1 480px; min-width: 0; padding: 28px 32px; display: flex; flex-direction: column; gap: 22px; }
.detail-head { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; flex-wrap: wrap; }
.detail-head p { margin-top: 4px; }
.actions { display: flex; gap: 8px; flex-wrap: wrap; }
.quote { margin: 0; padding: 24px 26px; background: #fff; border: 1px solid var(--line); border-radius: 12px; font-size: 19px; line-height: 1.55; white-space: pre-line; }
.quote.caption { font-size: 15px; padding: 14px 18px; }
.video video { width: 100%; max-height: 460px; border-radius: 12px; background: #000; display: block; }
.processing { padding: 40px; border-radius: 12px; background: var(--line-soft); color: var(--muted); text-align: center; }
.video .notice { margin-top: 10px; }
.stats { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: 14px; }
.consent .v { font-weight: 500; line-height: 1.45; }
.group { display: flex; flex-direction: column; gap: 10px; }
.tags { display: flex; gap: 6px; flex-wrap: wrap; align-items: center; }
.small-input { height: 30px; width: 140px; font-size: 13px; }
.danger { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; padding-top: 6px; border-top: 1px solid var(--line); }
.keys { margin-top: -10px; }
@media (max-width: 860px) {
  .list { max-width: none; border-right: 0; border-bottom: 1px solid var(--line); max-height: 50vh; overflow: auto; }
  .detail { padding: 22px 18px; }
}
</style>
