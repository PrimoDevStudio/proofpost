<script setup lang="ts">
const { spaces, space, loaded, load, select } = useSpace()
const api = useApi()
const route = useRoute()

const links = [
  { to: '/', label: 'Inbox' },
  { to: '/requests', label: 'Requests' },
  { to: '/widgets', label: 'Widgets' },
  { to: '/page', label: 'Collection page' },
  { to: '/import', label: 'Import' },
]

function active(to: string) {
  return to === '/' ? route.path === '/' : route.path.startsWith(to)
}

onMounted(async () => {
  if (!loaded.value) await load()
})

async function logout() {
  await api.post('/api/logout', {}, { auth: false })
  await navigateTo('/login')
}
</script>

<template>
  <div class="shell">
    <header class="top">
      <div class="bar">
        <NuxtLink to="/" class="brand"><img src="/favicon.svg" alt="" width="26" height="26">ProofPost</NuxtLink>
        <nav>
          <NuxtLink v-for="l in links" :key="l.to" :to="l.to" :class="{ on: active(l.to) }" :aria-current="active(l.to) ? 'page' : undefined">
            {{ l.label }}
            <span v-if="l.to === '/' && space?.newCount" class="count">{{ space.newCount }}</span>
          </NuxtLink>
        </nav>
        <div class="right">
          <select v-if="spaces.length > 1" class="select space" :value="space?.id" aria-label="Business" @change="select(Number(($event.target as HTMLSelectElement).value))">
            <option v-for="s in spaces" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
          <span v-else-if="space" class="muted">{{ space.name }}</span>
          <button class="link muted" type="button" @click="logout">Log out</button>
        </div>
      </div>
    </header>
    <main v-if="space" :key="space.id" class="main">
      <slot />
    </main>
    <div v-else-if="loaded" class="page">
      <div class="card empty">No business set up yet.</div>
    </div>
  </div>
</template>

<style scoped>
.shell { min-height: 100vh; display: flex; flex-direction: column; }
.top { background: #fff; border-bottom: 1px solid var(--line); position: sticky; top: 0; z-index: 5; }
.bar { padding: 0 28px; min-height: 58px; display: flex; align-items: center; gap: 24px; flex-wrap: wrap; }
.brand { font-family: var(--display); font-weight: 700; font-size: 18px; display: inline-flex; align-items: center; gap: 9px; }
nav { display: flex; gap: 20px; flex-wrap: wrap; }
nav a { color: var(--muted); display: inline-flex; align-items: center; gap: 6px; padding: 18px 0; border-bottom: 2px solid transparent; margin-bottom: -1px; }
nav a:hover { color: var(--ink); }
nav a.on { color: var(--ink); font-weight: 600; border-bottom-color: var(--ink); }
.count { background: var(--accent); color: var(--ink); border-radius: 10px; font-size: 11.5px; font-weight: 600; padding: 1px 7px; }
.right { margin-left: auto; display: flex; align-items: center; gap: 16px; }
.space { height: 34px; width: auto; }
.main { flex: 1; display: flex; flex-direction: column; min-height: 0; }
@media (max-width: 720px) {
  .bar { padding: 0 16px; gap: 12px; }
  nav { order: 3; width: 100%; overflow-x: auto; flex-wrap: nowrap; gap: 18px; }
  nav a { padding: 10px 0 12px; white-space: nowrap; }
}
</style>
