import { useMemo, type ReactNode } from 'react'
import { ErrorState, Skeleton } from '../components/ui'
import { ExamContext, examView, useFirstExam } from './exam'
import { useMeta } from './queries'

export function ExamProvider({ children, id }: { children: ReactNode; id?: string }) {
  const { exams, first } = useFirstExam()
  const meta = useMeta(id ?? first?.id ?? '')
  const profile = meta.data?.exam
  const value = useMemo(() => profile && examView(profile), [profile])
  if (exams.error) return <ErrorState error={exams.error} onRetry={() => exams.refetch()} />
  if (meta.error) return <ErrorState error={meta.error} onRetry={() => meta.refetch()} />
  if (!exams.isPending && !first) return <p>No exams available.</p>
  if (!value) return <Skeleton className="h-12 w-full" />
  return <ExamContext.Provider value={value}>{children}</ExamContext.Provider>
}
