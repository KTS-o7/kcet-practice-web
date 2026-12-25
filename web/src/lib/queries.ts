import { useQuery, type QueryClient } from '@tanstack/react-query'
import { api } from './api'
import { readShell } from './catalog'

export const qk = {
  exams: ['exams'] as const,
  me: ['me'] as const,
  meta: (exam: string) => ['meta', exam] as const,
  stats: (exam: string) => ['stats', exam] as const,
  attempts: (exam: string) => ['attempts', exam] as const,
  attempt: (id: string) => ['attempt', id] as const,
  admin: ['admin'] as const,
  adminStudent: (exam: string, id: string) => ['admin', 'student', exam, id] as const,
}

export const shell = readShell()

const metaQuery = (id: string) => ({ queryKey: qk.meta(id), queryFn: () => api.meta(id), staleTime: 10 * 60_000 })
const statsQuery = (id: string) => ({ queryKey: qk.stats(id), queryFn: () => api.stats(id) })
const historyQuery = (id: string) => ({ queryKey: qk.attempts(id), queryFn: () => api.attempts(id) })
export const attemptQuery = (id: string) => ({
  queryKey: qk.attempt(id),
  queryFn: () => api.attempt(id),
  staleTime: Infinity,
  refetchOnReconnect: false,
})

// Start independent reads in parallel. The destination subscribes to these same queries.
export function warmExam(client: QueryClient, id: string, path: string) {
  void client.prefetchQuery(metaQuery(id))
  if (path === '/' || path === '/progress') void client.prefetchQuery(statsQuery(id))
  if (path === '/' || path === '/history') void client.prefetchQuery(historyQuery(id))
}

export const useMe = () => useQuery({ queryKey: qk.me, queryFn: api.me, staleTime: Infinity, retry: false })
export const useExams = () => useQuery({ queryKey: qk.exams, queryFn: api.exams, initialData: shell?.exams, staleTime: Infinity })
export const useMeta = (exam: string) => useQuery({ ...metaQuery(exam), enabled: !!exam })
export const useStats = (exam: string) => useQuery({ ...statsQuery(exam), enabled: !!exam })
export const useAttempts = (exam: string) => useQuery({ ...historyQuery(exam), enabled: !!exam })
export const useAdminOverview = () => useQuery({ queryKey: qk.admin, queryFn: api.adminOverview, staleTime: 60_000, retry: false })
export const useAdminStudent = (exam: string, id: string, enabled = true) =>
  useQuery({ queryKey: qk.adminStudent(exam, id), queryFn: () => api.adminStudent(exam, id), staleTime: 60_000, retry: false, enabled })
