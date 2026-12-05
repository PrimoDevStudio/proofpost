<script setup lang="ts">
import type { Widget, WidgetSettings } from '~/composables/useApi'

useHead({ title: 'Widgets' })

declare global {
  interface Window { ProofPost?: { mount: (el: HTMLElement, opts: any) => void } }
}

const api = useApi()
const { space } = useSpace()
const widgets = ref<Widget[]>([])
const selectedId = ref<number | null>(null)
const form = ref<Widget | null>(null)
const feed = ref<any>(null)
const preview = ref<HTMLElement | null>(null)
const previewWidth = ref<'desktop' | 'phone'>('desktop')
const saving = ref(false)
const saved = ref(false)
const error = ref('')
const copied = ref(false)
const confirmDelete = ref(false)

const kinds = [
  { key: 'wall', label: 'Wall', hint: 'Masonry grid for a testimonials page or homepage section' },
  { key: 'carousel', label: 'Carousel', hint: 'One row that scrolls, for service pages' },
  { key: 'card', label: 'Card', hint: 'One testimonial at a time, for sidebars and checkout pages' },
] as const

const fonts = [
  { key: 'system', label: 'Clean sans' },
  { key: 'serif', label: 'Serif' },
  { key: 'inherit', label: 'Same as my site' },
]

const origin = computed(() => (import.meta.client ? window.location.origin : ''))
const snippet = computed(() => form.value
  ? `<div data-proofpost="${form.value.token}"></div>\n<script src="${origin.value}/embed.js" async><\/script>`
  : '')
const dirty = computed(() => {
  const w = widgets.value.find(x => x.id === selectedId.value)
  return !!(w && form.value && JSON.stringify(w) !== JSON.stringify(form.value))
})

function loadScript(): Promise<void> {
  if (window.ProofPost) return Promise.resolve()
  return new Promise((resolve, reject) => {
    const s = document.createElement('script')
    s.src = '/embed.js'
    s.onload = () => resolve()
    s.onerror = reject
    document.head.appendChild(s)
  })
}

async function select(id: number) {
  selectedId.value = id
  const w = widgets.value.find(x => x.id === id)!
  form.value = JSON.parse(JSON.stringify(w))
  confirmDelete.value = false
  saved.value = false
  const res = await fetch(`/api/public/widgets/${w.token}`)
  feed.value = await res.json()
  draw()
}

function draw() {
  if (!preview.value || !feed.value || !form.value || !window.ProofPost) return
  window.ProofPost.mount(preview.value, { feed: feed.value, settings: form.value.settings, kind: form.value.kind })
}

let drawTimer: ReturnType<typeof setTimeout>
watch(form, () => {
  saved.value = false
  clearTimeout(drawTimer)
  drawTimer = setTimeout(draw, 120)
}, { deep: true })
watch(previewWidth, () => nextTick(draw))

onMounted(async () => {
  await loadScript()
  widgets.value = await api.get<Widget[]>(`/api/spaces/${space.value!.id}/widgets`)
  if (widgets.value.length) await select(widgets.value[0].id)
})

async function create() {
  const w = await api.post<Widget>(`/api/spaces/${space.value!.id}/widgets`, {
    name: `Widget ${widgets.value.length + 1}`, kind: 'wall', autoAdd: false,
  })
  widgets.value.push(w)
  await select(w.id)
}

async function save() {
  if (!form.value) return
  saving.value = true
  error.value = ''
  try {
    const w = await api.put<Widget>(`/api/widgets/${form.value.id}`, form.value)
    widgets.value = widgets.value.map(x => (x.id === w.id ? w : x))
    form.value = JSON.parse(JSON.stringify(w))
    saved.value = true
  } catch (e: any) {
    error.value = Object.values(e.fields || {})[0] as string || e.message
  } finally {
    saving.value = false
  }
}

async function remove() {
  await api.del(`/api/widgets/${form.value!.id}`)
  widgets.value = widgets.value.filter(w => w.id !== form.value!.id)
  form.value = null
  feed.value = null
  if (widgets.value.length) await select(widgets.value[0].id)
}

async function copySnippet() {
  await navigator.clipboard.writeText(snippet.value)
  copied.value = true
  setTimeout(() => (copied.value = false), 1600)
}

function setHighlight(i: number, color: string) {
  const s = form.value!.settings as WidgetSettings
  const next = [...s.highlights]
  next[i] = color
  s.highlights = next
}
</script>

<template>
  <div class="page wide">
    <div class="page-head">
      <div>
        <h1>Widgets</h1>
        <p class="muted">Show approved testimonials on your site. Paste the snippet once; new approvals appear on their own.</p>
      </div>
      <button class="btn" type="button" @click="create">New widget</button>
    </div>

    <div v-if="widgets.length > 1" class="tabs" role="tablist">
      <button v-for="w in widgets" :key="w.id" type="button" role="tab" class="chip" :class="{ on: w.id === selectedId }" :aria-selected="w.id === selectedId" @click="select(w.id)">
        {{ w.name }}
      </button>
    </div>

    <div v-if="!widgets.length" class="card empty">
      No widgets yet.
      <button class="btn primary" type="button" @click="create">Create a widget</button>
    </div>

    <div v-if="form" class="builder">
      <form class="card settings" @submit.prevent="save">
        <div class="field">
          <label for="wname">Name</label>
          <input id="wname" v-model="form.name" class="input">
          <span class="hint">Only you see this. It is how the inbox lists the widget.</span>
        </div>

        <fieldset class="field">
          <legend class="label">Layout</legend>
          <label v-for="k in kinds" :key="k.key" class="radio">
            <input v-model="form.kind" type="radio" name="kind" :value="k.key">
            <span><b>{{ k.label }}</b><span class="muted small">{{ k.hint }}</span></span>
          </label>
        </fieldset>

        <label class="check"><input v-model="form.autoAdd" type="checkbox"> Add new approvals automatically</label>

        <div class="field">
          <label for="heading">Heading</label>
          <input id="heading" v-model="form.settings.heading" class="input" placeholder="Leave empty for no heading">
        </div>
        <div class="field">
          <label for="eyebrow">Line above the heading</label>
          <input id="eyebrow" v-model="form.settings.eyebrow" class="input" :placeholder="[space!.name, space!.location].filter(Boolean).join(', ')">
        </div>
        <label class="check"><input v-model="form.settings.showAverage" type="checkbox"> Show average rating</label>
        <label class="check"><input v-model="form.settings.showRating" type="checkbox"> Show stars on each testimonial</label>

        <div class="two">
          <div v-if="form.kind === 'wall'" class="field">
            <label for="cols">Columns, at most</label>
            <select id="cols" v-model.number="form.settings.maxColumns" class="select">
              <option :value="1">1</option><option :value="2">2</option><option :value="3">3</option>
            </select>
          </div>
          <div class="field">
            <label for="limit">Testimonials, at most</label>
            <input id="limit" v-model.number="form.settings.limit" class="input" type="number" min="1" max="100">
          </div>
        </div>

        <div class="field">
          <span class="label">Colors</span>
          <div class="colors">
            <label class="color"><input v-model="form.settings.background" type="color"> Background</label>
            <label class="color"><input v-model="form.settings.card" type="color"> Cards</label>
            <label class="color"><input v-model="form.settings.text" type="color"> Text</label>
            <label class="color"><input v-model="form.settings.muted" type="color"> Names</label>
          </div>
        </div>
        <div v-if="form.kind === 'wall'" class="field">
          <span class="label">Highlight cards</span>
          <span class="hint">Featured and very short testimonials get these colors, in turn.</span>
          <div class="colors">
            <label v-for="i in 3" :key="i" class="color">
              <input type="color" :value="form.settings.highlights[i - 1] || '#ffffff'" @input="setHighlight(i - 1, ($event.target as HTMLInputElement).value)">
              {{ i }}
            </label>
            <button class="link muted small" type="button" @click="form.settings.highlights = []">No highlights</button>
          </div>
        </div>
        <div class="two">
          <div class="field">
            <label for="radius">Corner radius</label>
            <input id="radius" v-model.number="form.settings.radius" type="range" min="0" max="28">
          </div>
          <div class="field">
            <label for="font">Font</label>
            <select id="font" v-model="form.settings.font" class="select">
              <option v-for="f in fonts" :key="f.key" :value="f.key">{{ f.label }}</option>
            </select>
          </div>
        </div>

        <p v-if="error" class="notice bad" role="alert">{{ error }}</p>
        <div class="save">
          <button class="btn primary" :disabled="saving || !dirty">{{ saved && !dirty ? 'Saved' : 'Save changes' }}</button>
          <template v-if="!confirmDelete">
            <button class="link muted small" type="button" @click="confirmDelete = true">Delete widget</button>
          </template>
          <template v-else>
            <span class="small">Sites using it will show nothing.</span>
            <button class="btn small danger" type="button" @click="remove">Delete</button>
          </template>
        </div>
      </form>

      <div class="right">
        <div class="card embed">
          <div class="embed-head">
            <h2>Embed code</h2>
            <button class="btn small" type="button" @click="copySnippet">{{ copied ? 'Copied' : 'Copy' }}</button>
          </div>
          <pre>{{ snippet }}</pre>
          <p class="muted small">Works on any site builder that accepts HTML. <a :href="`/w/${form.token}`" target="_blank" rel="noopener" class="link">Open it on its own page</a>, or use that address in an iframe.</p>
        </div>

        <div class="preview-head">
          <h2>Preview</h2>
          <span v-if="dirty" class="muted small">Unsaved changes are shown here only</span>
          <div class="chips">
            <button type="button" class="chip" :class="{ on: previewWidth === 'desktop' }" @click="previewWidth = 'desktop'">Desktop</button>
            <button type="button" class="chip" :class="{ on: previewWidth === 'phone' }" @click="previewWidth = 'phone'">Phone</button>
          </div>
        </div>
        <div class="stage" :class="previewWidth">
          <div ref="preview" />
        </div>
        <p v-if="feed && !feed.items.length" class="muted small">Approve a testimonial and tick this widget in the inbox to see it here.</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.page.wide { max-width: 1440px; }
.tabs { display: flex; gap: 6px; flex-wrap: wrap; }
.builder { display: grid; grid-template-columns: 340px minmax(0, 1fr); gap: 22px; align-items: start; }
.settings { padding: 20px; display: flex; flex-direction: column; gap: 16px; position: sticky; top: 80px; max-height: calc(100vh - 100px); overflow: auto; }
fieldset { border: 0; margin: 0; padding: 0; }
legend { padding: 0; margin-bottom: 6px; }
.radio { display: flex; gap: 10px; align-items: flex-start; padding: 10px 12px; border: 1px solid var(--field); border-radius: 8px; cursor: pointer; }
.radio:has(input:checked) { border-color: var(--ink); background: #fcfbf9; }
.radio input { margin: 3px 0 0; accent-color: var(--ink); }
.radio > span { display: flex; flex-direction: column; gap: 2px; }
.two { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.colors { display: flex; gap: 12px; flex-wrap: wrap; align-items: center; }
.save { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; padding-top: 4px; }
.right { display: flex; flex-direction: column; gap: 14px; min-width: 0; }
.embed { padding: 16px 18px; display: flex; flex-direction: column; gap: 10px; }
.embed-head { display: flex; justify-content: space-between; align-items: center; }
pre { margin: 0; background: #1a1917; color: #f3efe8; border-radius: 8px; padding: 12px 14px; font-size: 12.5px; overflow-x: auto; }
.preview-head { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.preview-head .chips { margin-left: auto; display: flex; gap: 6px; }
.stage { border: 1px solid var(--line); border-radius: 12px; overflow: hidden; background: #fff; margin: 0 auto; width: 100%; transition: max-width 0.2s; }
.stage.phone { max-width: 390px; }
@media (max-width: 980px) {
  .builder { grid-template-columns: 1fr; }
  .settings { position: static; max-height: none; }
}
</style>
