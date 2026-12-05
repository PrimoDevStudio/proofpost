<script setup lang="ts">
import QRCode from 'qrcode'
import type { CollectionRequest } from '~/composables/useApi'

useHead({ title: 'Requests' })

const api = useApi()
const { space } = useSpace()
const requests = ref<CollectionRequest[]>([])
const label = ref('')
const heading = ref('')
const fields = ref<Record<string, string>>({})
const copied = ref('')
const qr = ref<{ title: string; url: string; image: string } | null>(null)
const emailFor = ref<{ title: string; url: string } | null>(null)

const origin = computed(() => (import.meta.client ? window.location.origin : ''))
const generalLink = computed(() => `${origin.value}/c/${space.value!.slug}`)

function linkFor(r: CollectionRequest) {
  return `${generalLink.value}?r=${encodeURIComponent(r.code)}`
}

onMounted(async () => {
  requests.value = await api.get<CollectionRequest[]>(`/api/spaces/${space.value!.id}/requests`)
})

watch(label, (v) => {
  if (!heading.value || heading.value.startsWith('How did the ')) {
    heading.value = v.trim() ? `How did the ${v.trim().toLowerCase()} go?` : ''
  }
})

async function create() {
  fields.value = {}
  try {
    const r = await api.post<CollectionRequest>(`/api/spaces/${space.value!.id}/requests`, { label: label.value, heading: heading.value })
    requests.value.unshift(r)
    label.value = ''
    heading.value = ''
  } catch (e: any) {
    fields.value = e.fields || { label: e.message }
  }
}

async function remove(r: CollectionRequest) {
  await api.del(`/api/spaces/${space.value!.id}/requests/${r.id}`)
  requests.value = requests.value.filter(x => x.id !== r.id)
}

async function copy(text: string, key: string) {
  await navigator.clipboard.writeText(text)
  copied.value = key
  setTimeout(() => { if (copied.value === key) copied.value = '' }, 1600)
}

async function showQR(title: string, url: string) {
  qr.value = { title, url, image: await QRCode.toDataURL(url, { margin: 1, width: 640, color: { dark: '#1a1917', light: '#ffffff' } }) }
}

function email(url: string) {
  return `Hi,

Thanks again for choosing ${space.value!.name}. If you have a minute, we would love to hear how it went. You can write a few words or record a short video here:

${url}

It helps other people decide, and we read every one.

Thanks,
${space.value!.name}`
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h1>Requests</h1>
        <p class="muted">Send customers a link. One link per job type lets the page ask about the work you did.</p>
      </div>
    </div>

    <div class="card block">
      <div class="block-head">
        <div>
          <h2>General link</h2>
          <p class="muted small">Works for any customer. Put it in email signatures, invoices and receipts.</p>
        </div>
      </div>
      <div class="linkrow">
        <code class="url">{{ generalLink }}</code>
        <button class="btn small" type="button" @click="copy(generalLink, 'general')">{{ copied === 'general' ? 'Copied' : 'Copy link' }}</button>
        <button class="btn small" type="button" @click="showQR('General link', generalLink)">QR code</button>
        <button class="btn small" type="button" @click="emailFor = { title: 'General link', url: generalLink }">Email text</button>
        <a class="btn small" :href="generalLink" target="_blank" rel="noopener">Open</a>
      </div>
    </div>

    <form class="card block" @submit.prevent="create">
      <h2>New request link</h2>
      <div class="form-grid">
        <div class="field">
          <label for="label">Job or service</label>
          <input id="label" v-model="label" class="input" placeholder="Water heater replacement">
          <span v-if="fields.label" class="err">{{ fields.label }}</span>
        </div>
        <div class="field">
          <label for="heading">Question at the top of the page</label>
          <input id="heading" v-model="heading" class="input" :placeholder="space!.heading">
        </div>
      </div>
      <div><button class="btn primary">Create link</button></div>
    </form>

    <div v-if="requests.length" class="card">
      <table class="table">
        <thead><tr><th>Request</th><th>Opened</th><th>Testimonials</th><th /></tr></thead>
        <tbody>
          <tr v-for="r in requests" :key="r.id">
            <td>
              <div class="req-label">{{ r.label }}</div>
              <div class="muted small">{{ r.heading || space!.heading }}</div>
            </td>
            <td>{{ r.views }}</td>
            <td>{{ r.submissions }}</td>
            <td class="row-actions">
              <button class="btn small" type="button" @click="copy(linkFor(r), `r${r.id}`)">{{ copied === `r${r.id}` ? 'Copied' : 'Copy link' }}</button>
              <button class="btn small" type="button" @click="showQR(r.label, linkFor(r))">QR code</button>
              <button class="btn small" type="button" @click="emailFor = { title: r.label, url: linkFor(r) }">Email text</button>
              <button class="link muted small" type="button" @click="remove(r)">Delete</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div v-if="qr" class="overlay" @click.self="qr = null">
      <div class="card dialog" role="dialog" aria-modal="true" :aria-label="`QR code for ${qr.title}`">
        <h2>{{ qr.title }}</h2>
        <img :src="qr.image" :alt="`QR code linking to ${qr.url}`" width="280" height="280">
        <p class="muted small url-wrap">{{ qr.url }}</p>
        <div class="dialog-actions">
          <a class="btn primary" :href="qr.image" :download="`${qr.title.toLowerCase().replace(/[^a-z0-9]+/g, '-')}-qr.png`">Download PNG</a>
          <button class="btn" type="button" @click="qr = null">Close</button>
        </div>
      </div>
    </div>

    <div v-if="emailFor" class="overlay" @click.self="emailFor = null">
      <div class="card dialog wide" role="dialog" aria-modal="true" aria-label="Email text">
        <h2>Email text</h2>
        <p class="muted small">Paste this into your email or SMS tool. Edit it to sound like you.</p>
        <textarea class="textarea" rows="12" readonly :value="email(emailFor.url)" />
        <div class="dialog-actions">
          <button class="btn primary" type="button" @click="copy(email(emailFor!.url), 'email')">{{ copied === 'email' ? 'Copied' : 'Copy text' }}</button>
          <button class="btn" type="button" @click="emailFor = null">Close</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.block { padding: 20px 22px; display: flex; flex-direction: column; gap: 14px; }
.block-head { display: flex; justify-content: space-between; gap: 12px; }
.block-head p { margin-top: 4px; }
.linkrow { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.url { flex: 1 1 260px; min-width: 0; background: var(--line-soft); border-radius: 8px; padding: 8px 12px; font-size: 13px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.form-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 14px; }
.req-label { font-weight: 600; margin-bottom: 2px; }
.row-actions { display: flex; gap: 6px; justify-content: flex-end; align-items: center; flex-wrap: wrap; }
.overlay { position: fixed; inset: 0; background: rgba(26, 25, 23, 0.35); display: flex; align-items: center; justify-content: center; padding: 20px; z-index: 20; }
.dialog { padding: 24px; display: flex; flex-direction: column; gap: 14px; align-items: center; max-width: 360px; width: 100%; }
.dialog.wide { max-width: 560px; align-items: stretch; }
.dialog img { border: 1px solid var(--line); border-radius: 8px; }
.url-wrap { word-break: break-all; text-align: center; }
.dialog-actions { display: flex; gap: 8px; }
@media (max-width: 720px) {
  .table thead { display: none; }
  .table td { display: block; padding: 6px 16px; }
  .table td:first-child { padding-top: 14px; }
  .row-actions { justify-content: flex-start; padding-bottom: 14px !important; }
}
</style>
