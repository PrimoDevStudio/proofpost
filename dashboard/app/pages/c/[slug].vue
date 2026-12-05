<script setup lang="ts">
definePageMeta({ layout: 'blank' })

interface PublicSpace {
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
  maxVideoMb: number
  thankYou: string
  consentText: string
  request?: string
}

const route = useRoute()
const page = ref<PublicSpace | null>(null)
const notFound = ref(false)

const mode = ref<'text' | 'video'>('text')
const rating = ref(0)
const hover = ref(0)
const body = ref('')
const name = ref('')
const location = ref('')
const email = ref('')
const website = ref('')
const consent = ref(false)
const fields = ref<Record<string, string>>({})
const error = ref('')
const sending = ref(false)
const progress = ref(0)
const done = ref('')

// Video
const camera = ref<HTMLVideoElement | null>(null)
const stream = ref<MediaStream | null>(null)
const recorder = ref<MediaRecorder | null>(null)
const recording = ref(false)
const elapsed = ref(0)
const clip = ref<Blob | null>(null)
const clipUrl = ref('')
const clipSeconds = ref(0)
const cameraError = ref('')
const canRecord = ref(false)
let chunks: Blob[] = []
let timer: ReturnType<typeof setInterval> | undefined

const initials = computed(() => (page.value?.name || '').split(/\s+/).filter(Boolean).slice(0, 2).map(w => w[0]!.toUpperCase()).join(''))
const accentText = computed(() => readable(page.value?.accent || '#f2b134'))
const remaining = computed(() => Math.max(0, (page.value?.maxVideoSeconds || 90) - elapsed.value))

function readable(hex: string) {
  const h = hex.replace('#', '')
  const full = h.length === 3 ? h.split('').map(c => c + c).join('') : h
  const [r, g, b] = [0, 2, 4].map(i => parseInt(full.substr(i, 2), 16) / 255).map(c => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4))
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b! > 0.4 ? '#1a1917' : '#ffffff'
}

onMounted(async () => {
  canRecord.value = typeof window.MediaRecorder !== 'undefined' && !!navigator.mediaDevices?.getUserMedia
  const q = route.query.r ? `?r=${encodeURIComponent(String(route.query.r))}` : ''
  const res = await fetch(`/api/public/spaces/${encodeURIComponent(String(route.params.slug))}${q}`)
  if (!res.ok) {
    notFound.value = true
    return
  }
  page.value = await res.json()
  useHead({ title: `${page.value!.name}: leave a testimonial` })
})

onBeforeUnmount(stopCamera)

function pickMime() {
  const options = ['video/mp4;codecs=avc1', 'video/mp4', 'video/webm;codecs=vp9,opus', 'video/webm;codecs=vp8,opus', 'video/webm']
  return options.find(t => MediaRecorder.isTypeSupported(t)) || ''
}

async function startCamera() {
  cameraError.value = ''
  try {
    stream.value = await navigator.mediaDevices.getUserMedia({
      video: { facingMode: 'user', width: { ideal: 720 }, height: { ideal: 960 } },
      audio: true,
    })
    await nextTick()
    if (camera.value) {
      camera.value.srcObject = stream.value
      camera.value.muted = true
      await camera.value.play().catch(() => {})
    }
  } catch (e: any) {
    cameraError.value = e?.name === 'NotAllowedError'
      ? 'Camera access was blocked. Allow it in your browser settings, or upload a video from your phone instead.'
      : 'No camera found. You can upload a video file instead.'
  }
}

function stopCamera() {
  stream.value?.getTracks().forEach(t => t.stop())
  stream.value = null
  clearInterval(timer)
}

async function chooseVideo() {
  mode.value = 'video'
  fields.value = {}
  if (canRecord.value && !clip.value) await startCamera()
}

function chooseText() {
  mode.value = 'text'
  if (recording.value) stopRecording()
  stopCamera()
}

function startRecording() {
  if (!stream.value) return
  chunks = []
  const mimeType = pickMime()
  const rec = new MediaRecorder(stream.value, mimeType ? { mimeType, videoBitsPerSecond: 2_000_000 } : undefined)
  rec.ondataavailable = (e) => { if (e.data.size) chunks.push(e.data) }
  rec.onstop = () => {
    const blob = new Blob(chunks, { type: rec.mimeType || 'video/webm' })
    setClip(blob, elapsed.value)
    stopCamera()
  }
  rec.start(1000)
  recorder.value = rec
  recording.value = true
  elapsed.value = 0
  timer = setInterval(() => {
    elapsed.value++
    if (remaining.value <= 0) stopRecording()
  }, 1000)
}

function stopRecording() {
  clearInterval(timer)
  recording.value = false
  if (recorder.value?.state === 'recording') recorder.value.stop()
}

function setClip(blob: Blob, seconds: number) {
  if (clipUrl.value) URL.revokeObjectURL(clipUrl.value)
  clip.value = blob
  clipUrl.value = URL.createObjectURL(blob)
  clipSeconds.value = seconds
}

async function retake() {
  if (clipUrl.value) URL.revokeObjectURL(clipUrl.value)
  clip.value = null
  clipUrl.value = ''
  if (canRecord.value) await startCamera()
}

function uploadFile(e: Event) {
  const f = (e.target as HTMLInputElement).files?.[0]
  if (!f) return
  if (f.size > page.value!.maxVideoMb * 1024 * 1024) {
    fields.value = { video: `That video is over ${page.value!.maxVideoMb} MB. Trim it or record a shorter one.` }
    return
  }
  stopCamera()
  const v = document.createElement('video')
  v.preload = 'metadata'
  v.onloadedmetadata = () => setClip(f, Math.round(v.duration) || 0)
  v.onerror = () => setClip(f, 0)
  v.src = URL.createObjectURL(f)
}

function clock(s: number) {
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

function submit() {
  fields.value = {}
  error.value = ''
  if (!consent.value) {
    fields.value = { consent: 'Tick the box so we know we can share it.' }
    return
  }
  const form = new FormData()
  form.append('kind', mode.value)
  form.append('rating', String(rating.value))
  form.append('body', body.value)
  form.append('name', name.value)
  form.append('location', location.value)
  form.append('email', email.value)
  form.append('website', website.value)
  form.append('consent', 'yes')
  if (page.value!.request) form.append('request', page.value!.request)
  if (mode.value === 'video') {
    if (!clip.value) {
      fields.value = { video: 'Record or upload a video first.' }
      return
    }
    form.append('seconds', String(clipSeconds.value))
    form.append('video', clip.value, clip.value.type.includes('mp4') ? 'testimonial.mp4' : 'testimonial.webm')
  }

  sending.value = true
  progress.value = 0
  const xhr = new XMLHttpRequest()
  xhr.open('POST', `/api/public/spaces/${encodeURIComponent(page.value!.slug)}/testimonials`)
  xhr.upload.onprogress = (e) => { if (e.lengthComputable) progress.value = Math.round((e.loaded / e.total) * 100) }
  xhr.onload = () => {
    sending.value = false
    let data: any = {}
    try { data = JSON.parse(xhr.responseText) } catch { /* not json */ }
    if (xhr.status >= 200 && xhr.status < 300) {
      done.value = data.thankYou || page.value!.thankYou
      window.scrollTo({ top: 0 })
      return
    }
    fields.value = data.fields || {}
    error.value = data.fields ? '' : data.error || 'Something went wrong. Try again.'
  }
  xhr.onerror = () => {
    sending.value = false
    error.value = 'The connection dropped. Check your signal and try again.'
  }
  xhr.send(form)
}
</script>

<template>
  <div class="wrap" :style="{ '--brand': page?.brandColor, '--btn': page?.accent, '--btn-text': accentText }">
    <div v-if="notFound" class="col">
      <h1>This page does not exist</h1>
      <p class="muted">The link may have changed. Ask the business for a new one.</p>
    </div>

    <div v-else-if="page && done" class="col done" role="status">
      <div class="biz">
        <div class="logo" aria-hidden="true">{{ initials }}</div>
        <div><div class="biz-name">{{ page.name }}</div><div class="muted small">{{ page.location }}</div></div>
      </div>
      <h1>{{ done }}</h1>
      <p class="muted">Your testimonial was sent. It will appear on {{ page.name }}'s website once they have had a look.</p>
    </div>

    <form v-else-if="page" class="col" novalidate @submit.prevent="submit">
      <div class="biz">
        <div class="logo" aria-hidden="true">{{ initials }}</div>
        <div><div class="biz-name">{{ page.name }}</div><div v-if="page.location" class="muted small">{{ page.location }}</div></div>
      </div>

      <div>
        <h1>{{ page.heading }}</h1>
        <p class="intro muted">{{ page.intro }}</p>
      </div>

      <fieldset class="rating">
        <legend>Your rating <span class="muted opt">(optional)</span></legend>
        <div class="stars" @mouseleave="hover = 0">
          <button v-for="n in 5" :key="n" type="button" class="star" :class="{ on: n <= (hover || rating) }"
            :aria-label="`${n} ${n === 1 ? 'star' : 'stars'}`" :aria-pressed="rating === n"
            @mouseenter="hover = n" @click="rating = rating === n ? 0 : n">
            <svg width="22" height="22" viewBox="0 0 24 24" aria-hidden="true"><path d="m12 3 2.8 5.7 6.2.9-4.5 4.4 1 6.2L12 17.3 6.5 20.2l1-6.2L3 9.6l6.2-.9z" /></svg>
          </button>
        </div>
      </fieldset>

      <div v-if="page.allowVideo" class="modes" role="radiogroup" aria-label="How do you want to share it?">
        <button type="button" role="radio" :aria-checked="mode === 'text'" :class="{ on: mode === 'text' }" @click="chooseText">Write it</button>
        <button type="button" role="radio" :aria-checked="mode === 'video'" :class="{ on: mode === 'video' }" @click="chooseVideo">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="6" width="13" height="12" rx="2" /><path d="m16 10 5-3v10l-5-3" /></svg>
          Record a video
        </button>
      </div>

      <div v-if="mode === 'text'" class="field">
        <label for="body">{{ page.prompt }}</label>
        <textarea id="body" v-model="body" class="input area" rows="4" maxlength="2000" :aria-invalid="!!fields.body" />
        <span v-if="fields.body" class="err">{{ fields.body }}</span>
      </div>

      <div v-else class="video">
        <div v-if="clipUrl" class="screen">
          <video :src="clipUrl" controls playsinline />
        </div>
        <div v-else-if="stream" class="screen live">
          <video ref="camera" playsinline muted autoplay />
          <span v-if="recording" class="rec" aria-live="polite"><span class="dot" />{{ clock(elapsed) }} of {{ clock(page.maxVideoSeconds) }}</span>
        </div>
        <p v-if="cameraError" class="note">{{ cameraError }}</p>

        <div class="video-actions">
          <template v-if="clipUrl">
            <button type="button" class="ghost" @click="retake">Record again</button>
            <span class="muted small">{{ clock(clipSeconds) }} recorded</span>
          </template>
          <template v-else-if="stream">
            <button v-if="!recording" type="button" class="record" @click="startRecording"><span class="dot" />Start recording</button>
            <button v-else type="button" class="record stop" @click="stopRecording"><span class="square" />Stop</button>
            <span v-if="!recording" class="muted small">Up to {{ clock(page.maxVideoSeconds) }}. Say your name and what we did.</span>
          </template>
          <label class="upload">
            <input type="file" accept="video/*" capture="user" @change="uploadFile">
            <span>{{ clipUrl ? 'Use a different file' : 'Upload a video instead' }}</span>
          </label>
        </div>
        <span v-if="fields.video" class="err">{{ fields.video }}</span>

        <div class="field">
          <label for="caption">Anything to add? <span class="muted opt">(optional)</span></label>
          <input id="caption" v-model="body" class="input" maxlength="200">
        </div>
      </div>

      <div class="two">
        <div class="field">
          <label for="name">Name</label>
          <input id="name" v-model="name" class="input" autocomplete="name" :aria-invalid="!!fields.authorName">
          <span v-if="fields.authorName" class="err">{{ fields.authorName }}</span>
        </div>
        <div class="field">
          <label for="loc">{{ page.locationLabel }} <span class="muted opt">(optional)</span></label>
          <input id="loc" v-model="location" class="input">
        </div>
      </div>
      <div class="field">
        <label for="email">Email <span class="muted opt">(optional, never shown)</span></label>
        <input id="email" v-model="email" class="input" type="email" autocomplete="email">
      </div>
      <div class="hp" aria-hidden="true">
        <label for="website">Website</label>
        <input id="website" v-model="website" tabindex="-1" autocomplete="off">
      </div>

      <label class="consent">
        <input v-model="consent" type="checkbox" :aria-invalid="!!fields.consent">
        <span>{{ page.consentText }}</span>
      </label>
      <span v-if="fields.consent" class="err">{{ fields.consent }}</span>

      <p v-if="error" class="err box" role="alert">{{ error }}</p>

      <button class="send" :disabled="sending">
        <template v-if="sending && mode === 'video' && progress < 100">Uploading {{ progress }}%</template>
        <template v-else-if="sending">Sending</template>
        <template v-else>Send testimonial</template>
      </button>
      <p class="foot muted">Collected with ProofPost. Your email is only used if {{ page.name }} needs to reply.</p>
    </form>
  </div>
</template>

<style scoped>
.wrap { min-height: 100vh; background: #fff; color: #1a1917; font-size: 15px; display: flex; justify-content: center; }
.col { width: 100%; max-width: 440px; padding: 24px 22px 18px; display: flex; flex-direction: column; gap: 16px; }
.biz { display: flex; align-items: center; gap: 12px; }
.logo { width: 44px; height: 44px; border-radius: 10px; background: var(--brand); color: #fff; display: flex; align-items: center; justify-content: center; font-weight: 600; }
.biz-name { font-weight: 600; }
h1 { font-family: var(--display); font-weight: 700; font-size: 28px; line-height: 1.15; }
.intro { margin-top: 8px; line-height: 1.5; }
.done h1 { margin-top: 24px; }
.opt { font-weight: 400; }
fieldset { border: 0; margin: 0; padding: 0; }
legend { font-weight: 500; padding: 0; margin-bottom: 8px; }
.stars { display: flex; gap: 6px; }
.star { width: 48px; height: 48px; border: 1px solid var(--field); border-radius: 10px; background: #fff; display: flex; align-items: center; justify-content: center; cursor: pointer; }
.star svg { fill: none; stroke: #b5b0a8; stroke-width: 1.6; }
.star.on { background: #fff8ec; }
.star.on svg { fill: var(--btn); stroke: var(--btn); }
.modes { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.modes button { height: 46px; border: 1.5px solid var(--field); border-radius: 10px; background: #fff; font-weight: 500; display: flex; align-items: center; justify-content: center; gap: 8px; cursor: pointer; }
.modes button.on { background: #1a1917; border-color: #1a1917; color: #fff; }
.field label { font-weight: 500; }
.input { height: 44px; border-radius: 10px; font-size: 15px; }
.area { height: auto; padding: 12px; line-height: 1.5; resize: vertical; min-height: 110px; }
.two { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.two label { font-size: 14px; }
.video { display: flex; flex-direction: column; gap: 10px; }
.screen { position: relative; border-radius: 12px; overflow: hidden; background: #1a1917; aspect-ratio: 3 / 4; max-height: 52vh; }
.screen video { width: 100%; height: 100%; object-fit: cover; display: block; }
.live video { transform: scaleX(-1); }
.rec { position: absolute; left: 12px; top: 12px; background: rgba(26, 25, 23, 0.7); color: #fff; border-radius: 6px; padding: 4px 9px; font-size: 13px; display: flex; align-items: center; gap: 6px; }
.dot { width: 10px; height: 10px; border-radius: 5px; background: #e5484d; display: inline-block; }
.square { width: 10px; height: 10px; border-radius: 2px; background: #fff; display: inline-block; }
.video-actions { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.record { height: 44px; padding: 0 16px; border-radius: 10px; border: 1.5px solid #1a1917; background: #fff; font-weight: 600; display: inline-flex; align-items: center; gap: 8px; cursor: pointer; }
.record.stop { background: #1a1917; color: #fff; }
.ghost { height: 40px; padding: 0 14px; border-radius: 10px; border: 1.5px solid var(--field); background: #fff; cursor: pointer; }
.upload { cursor: pointer; text-decoration: underline; text-underline-offset: 2px; font-size: 14px; color: var(--body); }
.upload input { position: absolute; opacity: 0; width: 1px; height: 1px; }
.upload:focus-within { outline: 2px solid #1a1917; outline-offset: 2px; }
.note { font-size: 14px; color: var(--body); background: var(--line-soft); border-radius: 10px; padding: 10px 12px; }
.consent { display: flex; gap: 10px; align-items: flex-start; font-size: 13.5px; line-height: 1.45; color: var(--body); cursor: pointer; }
.consent input { width: 20px; height: 20px; margin: 0; accent-color: #1a1917; flex-shrink: 0; }
.err { color: var(--bad); font-size: 13px; }
.err.box { background: var(--bad-soft); padding: 10px 12px; border-radius: 10px; }
.send { height: 52px; border: none; border-radius: 12px; background: var(--btn); color: var(--btn-text); font-weight: 600; font-size: 16px; cursor: pointer; margin-top: 4px; }
.send:disabled { opacity: 0.7; cursor: default; }
.send:focus-visible, .modes button:focus-visible, .star:focus-visible, .record:focus-visible { outline: 2px solid #1a1917; outline-offset: 2px; }
.foot { text-align: center; font-size: 12px; }
.hp { position: absolute; left: -9999px; width: 1px; height: 1px; overflow: hidden; }
</style>
