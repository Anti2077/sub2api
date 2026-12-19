import { computed, inject, ref, watch } from 'vue'
import { routeLocationKey } from 'vue-router'

export function useModelSearch(enabled = true) {
  const route = inject(routeLocationKey, null)
  const searchQuery = ref('')
  const incoming = computed(() => {
    const model = route?.query.model
    return enabled && typeof model === 'string' && !model.includes(',') ? model.trim() : ''
  })
  watch(incoming, value => { searchQuery.value = value }, { immediate: true })
  const query = computed(() => searchQuery.value.trim().toLowerCase())
  const exact = computed(() => Boolean(incoming.value) && incoming.value === searchQuery.value)
  function matches(name: string) {
    return exact.value ? name === incoming.value : name.toLowerCase().includes(query.value)
  }
  function linkedModel(names: string[]) {
    if (exact.value) return incoming.value
    if (!query.value) return undefined
    const options = [...new Set(names.filter(matches))]
    const model = options.find(name => name.toLowerCase() === query.value) ?? (options.length === 1 ? options[0] : undefined)
    return model?.includes(',') ? undefined : model
  }
  return { searchQuery, query, exact, matches, linkedModel }
}
