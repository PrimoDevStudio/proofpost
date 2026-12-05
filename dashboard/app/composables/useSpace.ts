import type { Space } from './useApi'

const KEY = 'proofpost.space'

// The space being worked on. Most installs have one; agencies and
// multi-location businesses can switch between several.
export function useSpace() {
  const spaces = useState<Space[]>('spaces', () => [])
  const currentId = useState<number | null>('spaceId', () => {
    try { return Number(localStorage.getItem(KEY)) || null } catch { return null }
  })
  const loaded = useState('spacesLoaded', () => false)

  const space = computed(() => spaces.value.find(s => s.id === currentId.value) || spaces.value[0] || null)

  async function load() {
    spaces.value = await useApi().get<Space[]>('/api/spaces')
    loaded.value = true
  }

  function select(id: number) {
    currentId.value = id
    try { localStorage.setItem(KEY, String(id)) } catch { /* private mode */ }
  }

  function replace(updated: Space) {
    spaces.value = spaces.value.map(s => (s.id === updated.id ? { ...s, ...updated } : s))
  }

  return { spaces, space, loaded, load, select, replace }
}
