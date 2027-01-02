import { useAuthStore } from '@/stores/auth'

// Refresh the shared profile, never infer a balance from a quote or retry a purchase.
export function useMediaBalance() {
  const auth = useAuthStore()
  return () => {
    if (auth.isAuthenticated) void auth.refreshUser().catch(() => undefined)
  }
}
