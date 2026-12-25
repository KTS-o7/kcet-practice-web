import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useMemo, type ReactNode } from 'react'
import { useLocation } from 'react-router'
import { ErrorState, Skeleton } from '../components/ui'
import { ExamContext, examView } from './exam'
import { useExams, useMeta, warmExam } from './queries'

export function ExamProvider({ children, id }: { children: ReactNode; id: string }) {
  const exams = useExams()
  const multiple = (exams.data?.length ?? 0) > 1
  const { pathname } = useLocation()
  const client = useQueryClient()
  const meta = useMeta(id)
  const profile = meta.data?.exam
  const value = useMemo(() => profile && examView(profile, multiple), [profile, multiple])
  useEffect(() => {
    if (!profile) warmExam(client, id, pathname)
  }, [client, id, pathname, profile])
  useEffect(() => {
    if (profile) document.title = `Kaagada · ${profile.name} practice`
  }, [profile])
  if (exams.error) return <ErrorState error={exams.error} onRetry={() => exams.refetch()} />
  if (meta.error) return <ErrorState error={meta.error} onRetry={() => meta.refetch()} />
  if (!value || !exams.data) return <div aria-busy="true"><Skeleton className="h-12 w-full" /></div>
  return <ExamContext.Provider key={id} value={value}>{children}</ExamContext.Provider>
}
