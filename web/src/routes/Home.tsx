import { useExam } from '../lib/exam'
import { ArrowRightIcon, ClockIcon, LifebuoyIcon, PlayIcon, TrashIcon } from '@phosphor-icons/react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { lazy, Suspense, useEffect, useMemo, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { Dialog } from '../components/Dialog'
import { AttemptRow } from '../components/AttemptRow'
import { EmptyState, ErrorState, Meter, Skeleton, SubjectChip } from '../components/ui'
import { examPlan } from '../lib/paper'
import { warmPage, whenIdle } from '../lib/pages'
import { api } from '../lib/api'
import {
  minutesLabel,
  greeting,
  isLive,
  longToday,
  pct,
} from '../lib/format'
import { qk, useAttempts, useMe, useMeta, useStats } from '../lib/queries'
import type { Attempt, Meta, Stats, SubjectId } from '../lib/types'

const CatArchive = lazy(() => import('../components/CatArchive'))

export default function Home() {
  const exam = useExam()
  const me = useMe()
  const [archive, setArchive] = useState(false)
  const meta = useMeta(exam.id)
  const stats = useStats(exam.id)
  const attempts = useAttempts(exam.id)

  useEffect(() => whenIdle(() => warmPage('/practice')), [])

  const first = me.data?.name.split(' ')[0] ?? ''
  const name = first ? first.charAt(0).toUpperCase() + first.slice(1) : ''

  return (
    <div className="mx-auto max-w-[1040px]">
      <div className="mb-6 flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
        <h1 className="text-h1">
          {greeting()}
          {name && `, ${name}`}
        </h1>
        <p className="text-label font-medium text-muted">{longToday()}</p>
      </div>

      {me.data?.has_recovery === false && (
        <Link
          to={exam.href('/account#recovery')}
          className="card mb-6 flex items-center gap-3 px-4 py-3 shadow-[0_0_0_1px_var(--color-marked)] transition-colors hover:bg-raised"
        >
          <LifebuoyIcon size={22} weight="duotone" className="shrink-0 text-marked" aria-hidden />
          <span className="min-w-0 flex-1 text-label">
            <span className="font-semibold">Make a recovery code.</span>{' '}
            <span className="font-normal text-muted">It’s the only way back in if you forget your password.</span>
          </span>
          <ArrowRightIcon size={16} className="shrink-0 text-muted" aria-hidden />
        </Link>
      )}

      {me.data?.analytics === null && <AnalyticsAsk />}

      {attempts.error && <ErrorState className="mb-4" error={attempts.error} title="Couldn’t check for unfinished tests." onRetry={() => attempts.refetch()} />}
      {attempts.data && <ContinueStrip attempts={attempts.data} />}

      <section aria-label={exam.labels.section_plural} className={`grid gap-4 ${exam.sections.length === 1 ? '' : exam.sections.length === 2 || exam.sections.length === 4 ? 'md:grid-cols-2' : 'md:grid-cols-3'}`}>
        {meta.isPending || stats.isPending ? (
          exam.sectionIds.map((i) => <Skeleton key={i} className="h-[148px] rounded-[14px]" />)
        ) : meta.error || stats.error ? (
          <ErrorState
            className="md:col-span-3"
            error={meta.error ?? stats.error}
            onRetry={() => {
              void meta.refetch()
              void stats.refetch()
            }}
          />
        ) : (
          exam.sectionIds.map((s) => <SubjectCard key={s} subject={s} meta={meta.data} stats={stats.data} />)
        )}
      </section>

      {meta.data && <FullExamRow meta={meta.data} />}

      {exam.id === 'cat' && me.data && (
        <section className="card mt-4 flex flex-wrap items-center justify-between gap-3 px-5 py-4">
          <div>
            <h2 className="text-h2">CAT past papers</h2>
            <p className="text-label text-muted">2017–2026 · Browse by year, slot and section. Score your MCQs as you practise.</p>
          </div>
          <button className="btn btn-primary" onClick={() => setArchive(true)}>Browse papers</button>
          {archive && <Suspense fallback={<span role="status">Loading papers…</span>}>
            <CatArchive userId={me.data.id} close={() => setArchive(false)} />
          </Suspense>}
        </section>
      )}

      {(exam.practice_note || !!exam.resources?.length) && (
        <aside aria-label="Practice resources" className="mt-4 space-y-2 text-label text-muted">
          {exam.practice_note && <p>{exam.practice_note}</p>}
          <div className="flex flex-wrap gap-x-5 gap-y-2">
            {exam.resources?.map(({ url, label }) => (
              <a key={url} className="font-semibold underline underline-offset-4 hover:text-ink" href={url} target="_blank" rel="noopener noreferrer">
                {label} ↗
              </a>
            ))}
          </div>
        </aside>
      )}

      <div className="mt-8 grid gap-x-8 gap-y-8 lg:grid-cols-12">
        <section aria-labelledby="recent-h" className="lg:col-span-7">
          <div className="mb-3 flex items-baseline justify-between">
            <h2 id="recent-h" className="text-h2">
              Recent tests
            </h2>
            <Link to={exam.href('/history')} className="link text-label">
              All tests
            </Link>
          </div>
          <RecentList stats={stats.data} loading={stats.isPending} meta={meta.data} />
        </section>
        <section aria-labelledby="weak-h" className="lg:col-span-5">
          <div className="mb-3 flex items-baseline justify-between">
            <h2 id="weak-h" className="text-h2">
              Weak {exam.labels.chapter_plural.toLowerCase()}
            </h2>
            <Link to={exam.href('/progress')} className="link text-label">
              Progress
            </Link>
          </div>
          <WeakChapters stats={stats.data} loading={stats.isPending} />
        </section>
      </div>
    </div>
  )
}

function useNow(intervalMs: number) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), intervalMs)
    return () => clearInterval(t)
  }, [intervalMs])
  return now
}

function ContinueStrip({ attempts }: { attempts: Attempt[] }) {
  const exam = useExam()
  const now = useNow(15_000)
  const live = attempts.filter((a) => isLive(a, now / 1000))
  const a = live[0]
  const [confirm, setConfirm] = useState(false)
  const qc = useQueryClient()
  const navigate = useNavigate()
  const discard = useMutation({
    mutationFn: (id: string) => api.discard(id),
    onSuccess: () => {
      setConfirm(false)
      void qc.invalidateQueries({ queryKey: qk.attempts(exam.id) })
    },
  })
  if (!a) return null
  const left = a.duration_s ? a.started_at + a.duration_s - now / 1000 : null
  const leftLabel =
    left == null ? 'Untimed' : left >= 3600 ? `${Math.floor(left / 3600)} h ${Math.round((left % 3600) / 60)} min left` : `${Math.max(1, Math.round(left / 60))} min left`

  return (
    <section aria-label="Unfinished test" className="card mb-4 flex min-h-[72px] flex-wrap items-center gap-x-5 gap-y-3 px-5 py-3.5">
      <span aria-hidden className={`hidden h-9 w-1 rounded-full sm:block ${exam.sectionBg(a.subject)}`} />
      <div className="min-w-0 flex-1">
        <p className="label text-muted">Continue where you left off</p>
        <p className="truncate font-semibold">
          {a.title} <span className="font-normal text-muted">· {exam.attemptMeta(a)}</span>
        </p>
      </div>
      <p className="flex items-center gap-1.5 font-mono text-[14px] font-semibold num text-ink">
        <ClockIcon size={16} aria-hidden className="text-muted" />
        {leftLabel}
      </p>
      <div className="flex items-center gap-2">
        {live.length > 1 && (
          <Link to={exam.href('/history')} className="link mr-2 text-label">
            +{live.length - 1} more
          </Link>
        )}
        <button type="button" className="btn btn-ghost btn-sm text-muted" onClick={() => setConfirm(true)}>
          <TrashIcon size={16} aria-hidden /> Discard
        </button>
        <button type="button" className="btn btn-primary" onFocus={() => warmPage("/test")} onPointerEnter={() => warmPage("/test")} onClick={() => navigate(`/test/${a.id}`)}>
          <PlayIcon size={16} weight="fill" aria-hidden /> Continue
        </button>
      </div>
      <Dialog
        open={confirm}
        onClose={() => setConfirm(false)}
        title="Discard this test?"
        labelledBy="discard-h"
        footer={
          <>
            <button type="button" className="btn btn-secondary" onClick={() => setConfirm(false)}>
              Keep it
            </button>
            <button type="button" className="btn btn-primary" disabled={discard.isPending} onClick={() => discard.mutate(a.id)}>
              Discard test
            </button>
          </>
        }
      >
        <p className="text-muted">
          “{a.title}” and its answers will be deleted. It won’t count towards your progress.
        </p>
        {discard.error && <p className="mt-3 text-label text-wrong">{discard.error.message}</p>}
      </Dialog>
    </section>
  )
}

function SubjectCard({ subject, meta, stats }: { subject: SubjectId; meta: Meta; stats: Stats }) {
  const exam = useExam()
  const m = meta.subjects.find((s) => s.id === subject)
  const st = stats.subjects[subject]
  const bank = m?.count ?? 0
  const acc = st ? pct(st.correct, st.answered) : null
  const empty = bank === 0

  return (
    <article className="card relative flex min-h-[148px] flex-col overflow-hidden p-5">
      <span aria-hidden className={`absolute inset-x-0 top-0 h-[3px] ${exam.sectionBg(subject)}`} />
      <div className="flex items-baseline justify-between gap-3">
        <h2 className="text-h2">{exam.sectionName(subject)}</h2>
        <p className="caption text-muted num">{empty ? '' : `${bank} in the bank`}</p>
      </div>
      {empty ? (
        <div className="mt-auto">
          <p className="font-display text-[22px] leading-7 text-muted">Questions coming soon</p>
          <p className="caption mt-1 text-muted">Being checked against the {exam.labels.answer_key_kind} keys first.</p>
        </div>
      ) : (
        <div className="mt-auto flex items-end justify-between gap-3">
          <div>
            <p className="font-display text-stat font-semibold num">
              {acc == null ? <span className="text-muted">—</span> : `${acc}%`}
            </p>
            <p className="caption text-muted">
              {acc == null ? 'Not started yet' : `accuracy · ${st.unique} practised`}
            </p>
          </div>
          <Link to={exam.href(`/practice/${subject}`)} className="btn btn-secondary" aria-label={`Start ${exam.sectionName(subject)}`}>
            Start <ArrowRightIcon size={16} aria-hidden />
          </Link>
        </div>
      )}
    </article>
  )
}

function FullExamRow({ meta }: { meta: Meta }) {
  const exam = useExam()
  const plan = examPlan(meta, false)
  const missing = plan.sections.filter(s => s.count < s.config.questions).map(s => s.name)
  if (!plan.count) return null
  return (
    <section
      aria-label={exam.full_label}
      className="mt-4 flex flex-wrap items-center gap-x-5 gap-y-2 rounded-[14px] border border-line px-5 py-3.5"
    >
      <div className="hidden items-center gap-1 sm:flex" aria-hidden>
        {exam.sectionIds.map((s) => (
          <span key={s} className={`h-2 w-2 rounded-full ${exam.sectionBg(s)}`} />
        ))}
      </div>
      <div className="min-w-0 flex-1 basis-[260px]">
        <p className="font-semibold">
          {exam.full_label} <span className="font-normal text-muted">· {plan.count} questions, {minutesLabel(plan.seconds)}{plan.sections.length > 1 && !missing.length && `, all ${exam.paperCount} ${exam.labels.section_plural.toLowerCase()} back to back`}</span>
        </p>
        {missing.length > 0 && (
          <p className="caption text-muted">
            For now {missing.join(' and ')} {missing.length > 1 ? 'aren’t' : 'isn’t'} complete in
            the bank yet.
          </p>
        )}
      </div>
      <Link to={exam.href('/practice/all')} className="btn btn-secondary btn-sm">
        Set up <ArrowRightIcon size={14} aria-hidden />
      </Link>
    </section>
  )
}

function RecentList({ stats, loading, meta }: { stats?: Stats; loading: boolean; meta?: Meta }) {
  const exam = useExam()
  if (loading) {
    return (
      <div className="card divide-y divide-line">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="flex items-center gap-4 px-4 py-3.5">
            <Skeleton className="h-4 flex-1" />
            <Skeleton className="h-4 w-14" />
          </div>
        ))}
      </div>
    )
  }
  const list = stats?.attempts.slice(0, 5) ?? []
  if (!list.length) {
    const first = meta?.subjects.find(s => s.count > 0)
    if (!first) return <EmptyState title="No finished tests yet">Your results will appear here.</EmptyState>
    const firstSubject = first.id
    const count = Math.min(first.count, exam.quick.counts[0])
    return (
      <EmptyState
        title="No finished tests yet"
        action={
          <Link to={exam.href(`/practice/${firstSubject}?mode=quick&count=${count}&practice=1`)} className="btn btn-primary">
            Warm up with {count} {count === 1 ? 'question' : 'questions'}
          </Link>
        }
      >
        A short practice set is a good first step — you see right or wrong after each question.
      </EmptyState>
    )
  }
  return (
    <ul className="card divide-y divide-line overflow-hidden">
      {list.map((a) => (
        <AttemptRow key={a.id} a={a} />
      ))}
    </ul>
  )
}

function WeakChapters({ stats, loading }: { stats?: Stats; loading: boolean }) {
  const exam = useExam()
  const weak = useMemo(
    () =>
      (stats?.chapters ?? [])
        .filter((c) => c.answered >= 5)
        .map((c) => ({ ...c, acc: c.correct / c.answered }))
        .sort((a, b) => a.acc - b.acc || b.answered - a.answered)
        .slice(0, 5),
    [stats],
  )
  if (loading) {
    return (
      <div className="card space-y-4 p-4">
        {[0, 1, 2].map((i) => (
          <Skeleton key={i} className="h-8" />
        ))}
      </div>
    )
  }
  if (!weak.length) {
    return (
      <EmptyState title="Nothing to show yet">
        Once you’ve answered 5 or more questions in a {exam.labels.chapter.toLowerCase()}, the ones that need work appear here.
      </EmptyState>
    )
  }
  return (
    <ul className="card divide-y divide-line overflow-hidden">
      {weak.map((c) => (
        <li key={c.subject + c.chapter}>
          <Link
            to={exam.href(`/practice/${c.subject}?mode=chapter&chapters=${encodeURIComponent(c.chapter)}&practice=1`)}
            className="group block px-4 py-3 transition-colors duration-150 hover:bg-raised focus-visible:outline-offset-[-2px]"
            title={`Practise ${c.name}`}
          >
            <div className="flex items-baseline justify-between gap-3">
              <p className="min-w-0 truncate font-medium">{c.name}</p>
              <p className="shrink-0 text-label num">
                {Math.round(c.acc * 100)}%<span className="font-normal text-muted"> of {c.answered}</span>
              </p>
            </div>
            <div className="mt-2 flex items-center gap-2">
              <SubjectChip subject={c.subject} short />
              <Meter value={c.acc} className="flex-1" />
              <ArrowRightIcon size={14} className="text-muted opacity-0 transition-opacity group-hover:opacity-100" aria-hidden />
            </div>
          </Link>
        </li>
      ))}
    </ul>
  )
}

/** Accounts made before the analytics choice existed see this once: it's on, and they can turn it off. */
function AnalyticsAsk() {
  const me = useMe()
  const qc = useQueryClient()
  const [busy, setBusy] = useState(false)
  const answer = async (allow: boolean) => {
    setBusy(true)
    try {
      await api.setAnalytics(allow)
      if (me.data) qc.setQueryData(qk.me, { ...me.data, analytics: allow })
    } finally {
      setBusy(false)
    }
  }
  return (
    <section aria-label="Usage analytics" className="card mb-6 flex flex-wrap items-center gap-x-4 gap-y-3 px-4 py-3">
      <p className="min-w-[240px] flex-1 text-label">
        <span className="font-semibold">Kaagada uses usage analytics.</span>{' '}
        <span className="font-normal text-muted">
          Pages, clicks and tests go to PostHog under a random ID, never your name, to help us improve the site. You can turn it
          off now or any time on the Account page.
        </span>
      </p>
      <div className="flex gap-2">
        <button type="button" className="btn btn-secondary btn-sm" disabled={busy} onClick={() => void answer(false)}>
          Turn off
        </button>
        <button type="button" className="btn btn-primary btn-sm" disabled={busy} onClick={() => void answer(true)}>
          OK
        </button>
      </div>
    </section>
  )
}
