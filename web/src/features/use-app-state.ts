import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { fetchState, post } from '@/lib/api'
import type { AppState, SourceCatalogItem } from '@/types'

// keepStable 在内容没变时复用上一份数组，避免 Select 等订阅方每轮轮询都重建选项。
function keepStable<T>(prev: T | undefined, next: T | undefined): T | undefined {
  if (!prev || !next) return next
  try {
    return JSON.stringify(prev) === JSON.stringify(next) ? prev : next
  } catch {
    return next
  }
}

export function useAppState(refetchMs = 15_000, enabled = true) {
  return useQuery<AppState>({
    queryKey: ['state'],
    enabled,
    queryFn: async ({ signal, client }) => {
      const prev = client.getQueryData<AppState>(['state'])
      const next = await fetchState(signal, prev?.rowsRev)
      if (!next.rows && prev?.rows) next.rows = prev.rows
      next.sourceCatalog = keepStable<SourceCatalogItem[]>(prev?.sourceCatalog, next.sourceCatalog)
      return next
    },
    staleTime: 5_000,
    refetchInterval: query => {
      const state = query.state.data as AppState | undefined
      if (state?.coverQueue?.pending) return 3_000
      return state?.job?.running || state?.download?.running ? 1_500 : refetchMs
    },
    refetchOnWindowFocus: false,
  })
}

export function useToggleFav() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: ({ token, on }: { token: string; on: boolean }) =>
      post<{ ok: boolean }>('/api/fav', { tokens: [token], on }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['state'] }),
  })
}
