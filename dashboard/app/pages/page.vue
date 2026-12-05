<script setup lang="ts">
import type { Space } from '~/composables/useApi'

useHead({ title: 'Collection page' })

const api = useApi()
const { space, replace } = useSpace()
const form = ref<Space>(JSON.parse(JSON.stringify(space.value)))
const fields = ref<Record<string, string>>({})
const saved = ref(false)
const busy = ref(false)
const frameKey = ref(0)
const consentText = ref('')

const link = computed(() => `${import.meta.client ? window.location.origin : ''}/c/${space.value!.slug}`)

onMounted(async () => {
  const res = await api.get<{ consentText: string }>(`/api/spaces/${space.value!.id}`)
  consentText.value = res.consentText
})

watch(form, () => { saved.value = false }, { deep: true })

async function save() {
  busy.value = true
  fields.value = {}
  try {
    const updated = await api.put<Space>(`/api/spaces/${form.value.id}`, form.value)
    replace(updated)
    form.value = JSON.parse(JSON.stringify(updated))
    const res = await api.get<{ consentText: string }>(`/api/spaces/${updated.id}`)
    consentText.value = res.consentText
    frameKey.value++
    await nextTick()
    saved.value = true
  } catch (e: any) {
    fields.value = e.fields || {}
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="page wide">
    <div class="page-head">
      <div>
        <h1>Collection page</h1>
        <p class="muted">What customers see when they open your link.</p>
      </div>
      <a class="btn" :href="link" target="_blank" rel="noopener">Open page</a>
    </div>

    <div class="layout">
      <form class="card form" @submit.prevent="save">
        <h2>Business</h2>
        <div class="two">
          <div class="field">
            <label for="name">Name</label>
            <input id="name" v-model="form.name" class="input">
            <span v-if="fields.name" class="err">{{ fields.name }}</span>
          </div>
          <div class="field">
            <label for="location">Location</label>
            <input id="location" v-model="form.location" class="input" placeholder="Portland, OR">
          </div>
        </div>
        <div class="field">
          <label for="slug">Page address</label>
          <div class="prefix"><span class="muted">/c/</span><input id="slug" v-model="form.slug" class="input"></div>
          <span :class="fields.slug ? 'err' : 'hint'">{{ fields.slug || 'Changing this breaks links you have already sent.' }}</span>
        </div>
        <div class="two">
          <label class="color"><input v-model="form.brandColor" type="color"> Logo color</label>
          <label class="color"><input v-model="form.accent" type="color"> Button color</label>
        </div>

        <h2>Wording</h2>
        <div class="field">
          <label for="heading">Question</label>
          <input id="heading" v-model="form.heading" class="input">
          <span class="hint">Request links can ask about a specific job instead.</span>
        </div>
        <div class="field">
          <label for="intro">Line under the question</label>
          <input id="intro" v-model="form.intro" class="input">
        </div>
        <div class="field">
          <label for="prompt">Label above the text box</label>
          <input id="prompt" v-model="form.prompt" class="input">
        </div>
        <div class="field">
          <label for="loclabel">Second name field</label>
          <input id="loclabel" v-model="form.locationLabel" class="input" placeholder="Town or neighborhood">
          <span class="hint">For example Company, Role, Town or Neighborhood. It is always optional for the customer.</span>
        </div>
        <div class="field">
          <label for="thanks">Thank you message</label>
          <input id="thanks" v-model="form.thankYou" class="input">
        </div>

        <h2>Video</h2>
        <label class="check"><input v-model="form.allowVideo" type="checkbox"> Let customers record a video</label>
        <div v-if="form.allowVideo" class="field narrow">
          <label for="maxsec">Longest video, in seconds</label>
          <input id="maxsec" v-model.number="form.maxVideoSeconds" class="input" type="number" min="15" max="300">
          <span v-if="fields.maxVideoSeconds" class="err">{{ fields.maxVideoSeconds }}</span>
        </div>

        <div class="consent">
          <span class="label">Consent wording</span>
          <p>{{ consentText }}</p>
          <p class="muted small">Built from your business name and the second name field. The exact sentence is saved with every testimonial, so changing it later does not change what earlier customers agreed to.</p>
        </div>

        <div class="save">
          <button class="btn primary" :disabled="busy">{{ saved ? 'Saved' : 'Save page' }}</button>
        </div>
      </form>

      <div class="phone-wrap">
        <div class="phone">
          <iframe :key="frameKey" :src="`/c/${space!.slug}`" title="Collection page preview" />
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.page.wide { max-width: 1200px; }
.layout { display: grid; grid-template-columns: minmax(0, 1fr) 410px; gap: 28px; align-items: start; }
.form { padding: 22px; display: flex; flex-direction: column; gap: 16px; }
.form h2:not(:first-child) { margin-top: 10px; padding-top: 16px; border-top: 1px solid var(--line); }
.two { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; }
.narrow { max-width: 220px; }
.prefix { display: flex; align-items: center; gap: 6px; }
.consent { background: var(--line-soft); border-radius: 10px; padding: 14px 16px; display: flex; flex-direction: column; gap: 6px; }
.save { padding-top: 4px; }
.phone-wrap { position: sticky; top: 80px; }
.phone { width: 410px; height: 864px; border: 10px solid #1a1917; border-radius: 36px; overflow: hidden; background: #fff; }
.phone iframe { width: 390px; height: 844px; border: 0; display: block; }
@media (max-width: 1080px) {
  .layout { grid-template-columns: 1fr; }
  .phone-wrap { position: static; display: flex; justify-content: center; }
}
@media (max-width: 520px) {
  .two { grid-template-columns: 1fr; }
  .phone { transform: scale(0.8); transform-origin: top center; margin-bottom: -170px; }
}
</style>
