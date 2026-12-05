<script setup lang="ts">
useHead({ title: 'Import' })

interface Report {
  rows: number
  skipped: { line: number; reason: string }[]
  consentColumn: string
  preview: { line: number; name: string; body: string; rating: number; location: string }[]
  import?: { rowsAdded: number }
}
interface PastImport { id: number; filename: string; rowsAdded: number; rowsSkipped: number; createdAt: string }

const api = useApi()
const { space } = useSpace()
const file = ref<File | null>(null)
const report = ref<Report | null>(null)
const done = ref<Report | null>(null)
const error = ref('')
const busy = ref(false)
const past = ref<PastImport[]>([])
const input = ref<HTMLInputElement | null>(null)

onMounted(loadPast)

async function loadPast() {
  past.value = await api.get<PastImport[]>(`/api/spaces/${space.value!.id}/imports`)
}

async function send(preview: boolean) {
  if (!file.value) return
  busy.value = true
  error.value = ''
  const body = new FormData()
  body.append('file', file.value)
  try {
    const res = await api.post<Report>(`/api/spaces/${space.value!.id}/imports${preview ? '?preview=1' : ''}`, body)
    if (preview) {
      report.value = res
    } else {
      done.value = res
      report.value = null
      file.value = null
      if (input.value) input.value.value = ''
      await loadPast()
    }
  } catch (e: any) {
    error.value = e.message
    report.value = null
  } finally {
    busy.value = false
  }
}

function pick(e: Event) {
  file.value = (e.target as HTMLInputElement).files?.[0] || null
  done.value = null
  report.value = null
  if (file.value) send(true)
}

const reasons = computed(() => {
  const out: Record<string, number[]> = {}
  for (const s of report.value?.skipped || []) (out[s.reason] ||= []).push(s.line)
  return out
})

function lines(list: number[]) {
  return list.length > 8 ? `${list.slice(0, 8).join(', ')} and ${list.length - 8} more` : list.join(', ')
}
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div>
        <h1>Import</h1>
        <p class="muted">Bring in testimonials you already collected yourself, for example from a feedback form or survey export.</p>
      </div>
    </div>

    <div class="card block">
      <h2>What the file needs</h2>
      <ul>
        <li>A <b>name</b> column and a <b>testimonial</b> column (also recognized: text, comment, feedback, review, quote).</li>
        <li>A <b>consent</b> column (or permission, ok to publish). Only rows marked yes are imported.</li>
        <li>Optional: rating (1 to 5), location, email, date.</li>
      </ul>
      <p class="muted small">Everything lands in the inbox as new, so you review it before anything goes live. Reviews copied from Google, Facebook, Trustpilot and similar sites are not supported: their terms do not allow republishing them, and the people who wrote them did not agree to it.</p>
    </div>

    <div class="card block">
      <label class="drop">
        <input ref="input" type="file" accept=".csv,text/csv" @change="pick">
        <span v-if="!file"><b>Choose a CSV file</b><span class="muted"> up to 5 MB</span></span>
        <span v-else><b>{{ file.name }}</b><span class="muted"> {{ Math.ceil(file.size / 1024) }} KB</span></span>
      </label>

      <p v-if="error" class="notice bad" role="alert">{{ error }}</p>
      <p v-if="done?.import" class="notice ok" role="status">
        Imported {{ done.import.rowsAdded }} testimonials. <NuxtLink to="/" class="link">Review them in the inbox</NuxtLink>.
      </p>

      <template v-if="report">
        <div class="summary">
          <div class="stat"><div class="k">Ready to import</div><div class="v">{{ report.rows }}</div></div>
          <div class="stat"><div class="k">Skipped</div><div class="v">{{ report.skipped.length }}</div></div>
          <div class="stat"><div class="k">Consent column</div><div class="v">{{ report.consentColumn }}</div></div>
        </div>
        <div v-if="report.skipped.length" class="skipped">
          <p v-for="(ls, reason) in reasons" :key="reason" class="small"><b>{{ reason }}</b>: line {{ lines(ls) }}</p>
        </div>
        <div v-if="report.preview.length" class="preview">
          <span class="label">First rows</span>
          <div v-for="r in report.preview" :key="r.line" class="prow">
            <span class="muted small">Line {{ r.line }}, {{ r.name }}{{ r.location ? `, ${r.location}` : '' }}{{ r.rating ? `, ${r.rating} of 5` : '' }}</span>
            <span>{{ r.body }}</span>
          </div>
        </div>
        <div>
          <button class="btn primary" type="button" :disabled="busy || !report.rows" @click="send(false)">
            Import {{ report.rows }} {{ report.rows === 1 ? 'testimonial' : 'testimonials' }}
          </button>
        </div>
      </template>
    </div>

    <div v-if="past.length" class="card">
      <table class="table">
        <thead><tr><th>File</th><th>Imported</th><th>Skipped</th><th>When</th></tr></thead>
        <tbody>
          <tr v-for="p in past" :key="p.id">
            <td>{{ p.filename }}</td><td>{{ p.rowsAdded }}</td><td>{{ p.rowsSkipped }}</td><td>{{ ago(p.createdAt) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<style scoped>
.block { padding: 20px 22px; display: flex; flex-direction: column; gap: 14px; }
ul { margin: 0; padding-left: 18px; display: flex; flex-direction: column; gap: 6px; line-height: 1.5; }
.drop { border: 1.5px dashed #d3cec6; border-radius: 12px; padding: 28px; text-align: center; cursor: pointer; display: block; }
.drop:hover, .drop:focus-within { border-color: var(--ink); background: #fcfbf9; }
.drop input { position: absolute; opacity: 0; width: 1px; height: 1px; }
.summary { display: grid; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); gap: 12px; }
.skipped { background: var(--line-soft); border-radius: 10px; padding: 12px 14px; display: flex; flex-direction: column; gap: 4px; }
.preview { display: flex; flex-direction: column; gap: 8px; }
.prow { display: flex; flex-direction: column; gap: 2px; padding: 10px 0; border-top: 1px solid var(--line-soft); line-height: 1.45; }
</style>
