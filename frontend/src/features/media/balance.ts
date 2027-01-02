import { onScopeDispose, ref, watch } from 'vue'
import { useAuthStore } from '@/stores/auth'

// Refresh the shared profile, never infer a balance from a quote or retry a purchase.
export function useMediaBalance() {
  const auth = useAuthStore()
  return () => {
    if (auth.isAuthenticated) void auth.refreshUser().catch(() => undefined)
  }
}

// A synchronous image response has no ledger ID. Read authoritative snapshots
// over a short window, never infer settlement from a change in the wallet.
export function useImageBalance() {
  const auth = useAuthStore()
  const status = ref<'syncingBalance' | 'checkUsage' | ''>('')
  const session = auth.captureSession()
  let timer: ReturnType<typeof setTimeout> | undefined
  let deadline: ReturnType<typeof setTimeout> | undefined
  const controller = new AbortController()
  const { signal } = controller
  function stop() {
    clearTimeout(timer)
    clearTimeout(deadline)
    controller.abort()
    status.value = ''
  }
  onScopeDispose(stop)
  watch(() => auth.isAuthenticated, loggedIn => { if (!loggedIn) stop() }, { flush: 'sync' })

  function sync() {
    if (signal.aborted || !session() || status.value) return
    const initial = auth.user?.balance
    status.value = 'syncingBalance'
    const delays = [600, 1200, 2400]
    function finish(changed: boolean) {
      stop()
      if (!changed && session()) status.value = 'checkUsage'
    }
    deadline = setTimeout(() => finish(false), 8000)
    async function read() {
      if (signal.aborted || !session()) return stop()
      let success = false
      try {
        await auth.refreshUser(signal)
        success = true
      } catch {
        // Only the read can be retried. Never submit another image.
      }
      if (signal.aborted) return
      if (!session()) return stop()
      const delay = delays.shift()
      if (delay === undefined) finish(success && auth.user?.balance !== initial)
      else timer = setTimeout(read, delay)
    }
    void read()
  }
  return { status, sync }
}
