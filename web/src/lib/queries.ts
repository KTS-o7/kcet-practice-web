import { useQuery } from '@tanstack/react-query'
import { api } from './api'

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

export const useMe = () => useQuery({ queryKey: qk.me, queryFn: api.me, staleTime: Infinity, retry: false })
export const useExams = () => useQuery({ queryKey: qk.exams, queryFn: api.exams, staleTime: Infinity })
export const useMeta = (exam: string) => useQuery({ queryKey: qk.meta(exam), queryFn: () => api.meta(exam), enabled: !!exam, staleTime: 10 * 60_000 })
export const useStats = (exam: string) => useQuery({ queryKey: qk.stats(exam), queryFn: () => api.stats(exam), enabled: !!exam })
export const useAttempts = (exam: string) => useQuery({ queryKey: qk.attempts(exam), queryFn: () => api.attempts(exam), enabled: !!exam })
export const useAdminOverview = () => useQuery({ queryKey: qk.admin, queryFn: api.adminOverview, staleTime: 60_000, retry: false })
export const useAdminStudent = (exam: string, id: string, enabled = true) =>
  useQuery({ queryKey: qk.adminStudent(exam, id), queryFn: () => api.adminStudent(exam, id), staleTime: 60_000, retry: false, enabled })
