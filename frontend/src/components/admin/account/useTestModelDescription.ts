import { computed, ref, shallowRef, watch, type Ref } from 'vue'
import { adminAPI } from '@/api/admin'
import type { AccountTestModel } from '@/api/admin/accounts'

export interface TestDialogScope {
  accountId: number
  platform: string
  revision: number
}

function matchesProbe(model: AccountTestModel, id: string, fixed: boolean): boolean {
  if (model?.model_id !== id || !model.resolved_model_id?.trim()) return false
  if (model.fixed_model !== fixed) return false
  if (fixed) return model.test_kind === 'typesafe' && model.supports_compact === false
  return (model.test_kind === 'image' && model.supports_compact === false) ||
    (model.test_kind === 'text' && model.supports_compact === true)
}

export function useTestModelDescription(scope: Ref<TestDialogScope | null>, selected: Ref<string>) {
  const attempt = ref(0)
  const request = computed(() => {
    const dialog = scope.value
    if (!dialog || !['openai', 'typesafe'].includes(dialog.platform)) return null
    const fixed = dialog.platform === 'typesafe'
    const id = fixed ? 'jev-latest' : selected.value.trim()
    return id ? { dialog, id, fixed, attempt: attempt.value } : null
  })

  // A fresh request object also distinguishes A → B → A and same-account reopens.
  // Derive pending from its result so an old finally cannot unlock a newer request.
  const result = shallowRef<{ request: NonNullable<typeof request.value>; model: AccountTestModel | null }>()
  const current = computed(() => result.value?.request === request.value ? result.value : null)
  const description = computed(() => current.value?.model ?? null)
  const resolving = computed(() => !!request.value && !current.value)
  const failed = computed(() => !!current.value && !description.value)

  watch(request, async target => {
    result.value = undefined
    if (!target) return
    try {
      const model = await adminAPI.accounts.getTestModel(target.dialog.accountId, target.id)
      if (request.value !== target) return
      result.value = { request: target, model: matchesProbe(model, target.id, target.fixed) ? model : null }
    } catch {
      if (request.value === target) result.value = { request: target, model: null }
    }
  })

  return { description, resolving, failed, retry: () => { attempt.value++ } }
}
