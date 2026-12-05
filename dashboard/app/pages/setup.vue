<script setup lang="ts">
definePageMeta({ layout: 'blank' })
useHead({ title: 'Set up ProofPost' })

const api = useApi()
const form = reactive({ business: '', name: '', email: '', password: '' })
const fields = ref<Record<string, string>>({})
const error = ref('')
const busy = ref(false)

onMounted(async () => {
  const s = await api.get<{ needsSetup: boolean }>('/api/setup', { auth: false })
  if (!s.needsSetup) await navigateTo('/login')
})

async function submit() {
  busy.value = true
  error.value = ''
  fields.value = {}
  try {
    await api.post('/api/setup', form, { auth: false })
    useState('spacesLoaded').value = false
    await navigateTo('/page')
  } catch (e: any) {
    error.value = e.message
    fields.value = e.fields || {}
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="auth">
    <form class="card box" @submit.prevent="submit">
      <span class="brand">ProofPost</span>
      <div>
        <h1>Set up your install</h1>
        <p class="muted" style="margin-top: 6px">This creates the first account. Add more later with <code>proofpost user add</code>.</p>
      </div>
      <p v-if="error && !Object.keys(fields).length" class="notice bad" role="alert">{{ error }}</p>
      <div class="field">
        <label for="business">Business name</label>
        <input id="business" v-model="form.business" class="input" autocomplete="organization">
        <span v-if="fields.business" class="err">{{ fields.business }}</span>
      </div>
      <div class="field">
        <label for="name">Your name</label>
        <input id="name" v-model="form.name" class="input" autocomplete="name">
        <span v-if="fields.name" class="err">{{ fields.name }}</span>
      </div>
      <div class="field">
        <label for="email">Email</label>
        <input id="email" v-model="form.email" class="input" type="email" autocomplete="username">
        <span v-if="fields.email" class="err">{{ fields.email }}</span>
      </div>
      <div class="field">
        <label for="password">Password</label>
        <input id="password" v-model="form.password" class="input" type="password" autocomplete="new-password">
        <span :class="fields.password ? 'err' : 'hint'">{{ fields.password || 'At least 10 characters.' }}</span>
      </div>
      <button class="btn primary" :disabled="busy">Create account</button>
    </form>
  </div>
</template>

<style scoped>
.auth { min-height: 100vh; display: flex; align-items: center; justify-content: center; padding: 24px; }
.box { width: 100%; max-width: 420px; padding: 28px; display: flex; flex-direction: column; gap: 16px; }
.brand { font-family: var(--display); font-weight: 700; font-size: 18px; }
code { font-size: 12px; background: var(--line-soft); padding: 1px 5px; border-radius: 4px; }
</style>
