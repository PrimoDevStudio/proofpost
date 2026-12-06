<script setup lang="ts">
definePageMeta({ layout: 'blank' })
useHead({ title: 'Log in to ProofPost' })

const api = useApi()
const email = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)
const demo = ref(false)

onMounted(async () => {
  const s = await api.get<{ needsSetup: boolean, demo?: boolean }>('/api/setup', { auth: false })
  if (s.needsSetup) await navigateTo('/setup')
  demo.value = !!s.demo
  if (demo.value) {
    email.value = 'demo@example.com'
    password.value = 'proofpost-demo'
  }
})

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await api.post('/api/login', { email: email.value, password: password.value }, { auth: false })
    useState('spacesLoaded').value = false
    await navigateTo('/')
  } catch (e: any) {
    error.value = e.message
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="auth">
    <form class="card box" @submit.prevent="submit">
      <span class="brand">ProofPost</span>
      <h1>Log in</h1>
      <p v-if="demo" class="notice">This is a public demo, filled in for you. Everything resets at 03:00 UTC, and video uploads are off.</p>
      <p v-if="error" class="notice bad" role="alert">{{ error }}</p>
      <div class="field">
        <label for="email">Email</label>
        <input id="email" v-model="email" class="input" type="email" autocomplete="username" required>
      </div>
      <div class="field">
        <label for="password">Password</label>
        <input id="password" v-model="password" class="input" type="password" autocomplete="current-password" required>
      </div>
      <button class="btn primary" :disabled="busy">{{ busy ? 'Logging in' : 'Log in' }}</button>
      <p v-if="!demo" class="muted small">Forgot it? Run <code>proofpost user password</code> on the server.</p>
    </form>
  </div>
</template>

<style scoped>
.auth { min-height: 100vh; display: flex; align-items: center; justify-content: center; padding: 24px; }
.box { width: 100%; max-width: 380px; padding: 28px; display: flex; flex-direction: column; gap: 16px; }
.brand { font-family: var(--display); font-weight: 700; font-size: 18px; }
code { font-size: 12px; background: var(--line-soft); padding: 1px 5px; border-radius: 4px; }
</style>
