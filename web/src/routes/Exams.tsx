import { ArrowLeftIcon, ArrowRightIcon, CheckIcon } from '@phosphor-icons/react'
import { useEffect } from 'react'
import { Link, Navigate, Outlet, useLocation } from 'react-router'
import { ThemeToggle, UserMenu, Wordmark } from '../components/Shell'
import { EmptyState, ErrorState, Skeleton } from '../components/ui'
import { track } from '../lib/analytics'
import { chooseExam, readPreference, savePreference, scopedHref } from '../lib/catalog'
import { ExamProvider } from '../lib/ExamProvider'
import { minutesLabel, plural } from '../lib/format'
import { useExams, useMe, useMeta } from '../lib/queries'
import type { ExamSummary } from '../lib/types'

/** Resolve an explicit link before the per-account preference. Attempts resolve by ID instead. */
export default function Exams() {
  const { pathname, search } = useLocation()
  const user = useMe().data!
  const catalog = useExams()
  const exams = catalog.data ?? []
  const explicit = new URLSearchParams(search).get('exam')
  const selected = chooseExam(exams, explicit, readPreference(user.id))
  const multiple = exams.length > 1
  const choosing = !selected || pathname === '/exams'
  useEffect(() => {
    if (choosing) document.title = 'Kaagada · Choose an exam'
    else if (multiple && selected && !pathname.startsWith('/admin')) savePreference(user.id, selected.id)
  }, [choosing, multiple, pathname, selected, user.id])

  if (catalog.isPending) return <Skeleton className="h-12 w-full" />
  if (catalog.error) return <ErrorState error={catalog.error} onRetry={() => catalog.refetch()} />
  if (!exams.length) return <EmptyState title="No exams available">Please check again later.</EmptyState>
  if (pathname === '/exams' && !multiple && selected) return <Navigate to="/" replace />

  if (selected && !choosing) {
    // Pin unscoped bookmarks so a later change in a different tab cannot rewrite history.
    if (multiple && explicit === null) return <Navigate replace to={scopedHref(pathname + search, selected.id)} />
    return <ExamProvider id={selected.id}><Outlet /></ExamProvider>
  }
  return (
    <div className="min-h-dvh">
      <header className="border-b border-line">
        <div className="mx-auto flex h-12 max-w-[1120px] items-center gap-2 px-4 sm:px-6">
          <Wordmark className="mr-auto" />
          <ThemeToggle />
          <UserMenu name={user.name} admin={user.admin} />
        </div>
      </header>
      <main className="mx-auto max-w-3xl px-4 py-10 sm:px-6 sm:py-16">
        {selected && (
          <Link className="mb-5 inline-flex items-center gap-1.5 text-label text-muted hover:text-ink" to={scopedHref('/', selected.id)}>
            <ArrowLeftIcon size={14} aria-hidden /> Back to {selected.name}
          </Link>
        )}
        <h1 className="text-h1">Choose an exam</h1>
        <p className="mt-2 text-muted">
          {explicit !== null && !selected ? 'That exam is unavailable. Choose another to continue.' :
            'Your tests and progress are saved separately for each exam.'}
        </p>
        <ul className="mt-6 space-y-3">
          {exams.map((exam) => (
            <li key={exam.id}>
              <ExamCard exam={exam} current={selected?.id === exam.id} multiple={multiple} />
            </li>
          ))}
        </ul>
      </main>
    </div>
  )
}

function ExamCard({ exam, current, multiple }: { exam: ExamSummary; current: boolean; multiple: boolean }) {
  const meta = useMeta(exam.id)
  const profile = meta.data?.exam
  const seconds = profile?.sections.reduce((sum, s) => sum + (s.paper ?? profile.paper).duration_s, 0) ?? 0
  const count = meta.data?.subjects.reduce((sum, s) => sum + s.count, 0) ?? 0
  return (
    <Link
      to={scopedHref('/', multiple ? exam.id : undefined)}
      onClick={() => track('exam_selected', { exam: exam.id })}
      className="card group flex items-center gap-4 p-5 hover:border-accent sm:p-6"
    >
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-3">
          <h2 className="text-h2">{exam.name}</h2>
          {current && <span className="chip"><CheckIcon size={14} aria-hidden /> Current</span>}
        </div>
        {profile ? (
          <>
            <p className="mt-1">{profile.sections.map(s => s.name).join(' · ')}</p>
            <p className="caption mt-2 text-muted num">
              {plural(count, 'question')} in the bank · Full test {minutesLabel(seconds)}
            </p>
          </>
        ) : meta.error ? <p className="mt-1 text-muted">Open to retry loading this exam.</p> :
          <Skeleton className="mt-2 h-10 w-2/3" />}
      </div>
      <ArrowRightIcon className="shrink-0 text-accent" size={20} aria-hidden />
    </Link>
  )
}
