import { useExam } from '../lib/exam'
import {
  ArrowClockwiseIcon,
  ArrowLeftIcon,
  ArrowRightIcon,
  CheckIcon,
  CircleHalfIcon,
  ClockIcon,
  MinusIcon,
  XIcon,
} from '@phosphor-icons/react'
import { memo, useCallback, useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { ReportDialog } from '../components/ReportDialog'
import { ReviewRow, type Row } from '../components/test/ReviewRow'
import { EmptyState, SubjectChip } from '../components/ui'
import { outcomeOf } from '../lib/choices'
import { duration, pct, qtime, relDay, retakeHref } from '../lib/format'
import { marksLabel } from '../lib/paper'
import type { AttemptDetail, SubjectId } from '../lib/types'

type Filter = 'all' | 'wrong' | 'skipped' | 'marked' | 'slow'

/** Counts up to the score on its own, so the animation never rerenders the review list. */
const ScoreCount = memo(function ScoreCount({ value }: { value: number }) {
  const reduce = typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
  const [progress, setProgress] = useState(reduce ? 1 : 0)
  useEffect(() => {
    if (reduce) return
    let raf = 0
    const t0 = performance.now()
    const tick = (t: number) => {
      const p = Math.min(1, (t - t0) / 600)
      setProgress(p)
      if (p < 1) raf = requestAnimationFrame(tick)
    }
    raf = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(raf)
  }, [value, reduce])
  const eased = 1 - Math.pow(1 - progress, 3)
  return <>{progress < 1 ? Math.round(value * eased) : value}</>
})

export default function Results({ d }: { d: AttemptDetail }) {
  const exam = useExam()
  const a = d.attempt
  const rows: Row[] = useMemo(() => {
    const rmap = new Map(d.responses.map((r) => [r.qid, r]))
    return d.questions.map((q, i) => {
      const r = rmap.get(q.id)
      const rv = d.review[q.id]
      return { i, q, r, rv, status: outcomeOf(r?.choices, rv), time: r?.time_ms ?? 0, marks: rv?.marks ?? 0 }
    })
  }, [d])

  const n = rows.length
  const tally = useMemo(() => {
    const t = { correct: 0, partial: 0, wrong: 0, skipped: 0 }
    for (const r of rows) t[r.status]++
    return t
  }, [rows])
  const score = a.score ?? 0
  const max = a.max_score || n
  const took = Math.max(0, (a.submitted_at ?? a.started_at) - a.started_at)
  const answeredTime = rows.reduce((s, r) => s + r.time, 0)
  // Wall-clock can under-report (resumed tests, same-second seeds); never show less than the time spent on questions.
  const tookRaw = Math.max(took, Math.round(answeredTime / 1000))
  const tookCapped = a.duration_s ? Math.min(tookRaw, a.duration_s) : tookRaw
  const p = pct(score, max) ?? 0

  const median = useMemo(() => {
    const ts = rows.map((r) => r.time).filter((t) => t > 0).sort((x, y) => x - y)
    if (!ts.length) return 0
    const m = Math.floor(ts.length / 2)
    return ts.length % 2 ? ts[m] : (ts[m - 1] + ts[m]) / 2
  }, [rows])

  // A full test is marked per section. Older tests only stored the raw counts.
  const sections = useMemo(() => {
    if (a.subject !== 'all') return []
    if (a.section_scores) {
      return exam.sectionIds.flatMap((id) => {
        const s = a.section_scores?.[id]
        return s ? [{ id, score: s.score, max: s.max_score }] : []
      })
    }
    return exam.sectionIds.flatMap((id) => {
      const rs = rows.filter((r) => r.q.subject === id)
      return rs.length ? [{ id, score: rs.filter((r) => r.status === 'correct').length, max: rs.length }] : []
    })
  }, [a, exam, rows])

  const chaptersPracticed = [...new Set(rows.filter((r) => r.status !== 'correct').map((r) => r.q.chapter))]

  return (
    <div className="mx-auto max-w-[1040px]">
      <Link to="/" className="mb-3 inline-flex items-center gap-1.5 text-label text-muted hover:text-ink">
        <ArrowLeftIcon size={14} aria-hidden /> Home
      </Link>
      <header className="mb-5 flex flex-wrap items-end justify-between gap-3">
        <div className="min-w-0">
          <h1 className="text-h1">{a.title}</h1>
          <p className="mt-1 flex flex-wrap items-center gap-2 text-muted">
            <SubjectChip subject={a.subject} />
            <span>
              {exam.attemptMeta(a)} · {relDay(a.submitted_at ?? a.started_at, true)}
            </span>
          </p>
        </div>
        <Link to={retakeHref(a)} className="btn btn-secondary">
          <ArrowClockwiseIcon size={16} aria-hidden /> Retake similar
        </Link>
      </header>

      {/* Marks + accuracy */}
      <section aria-label="Score" className="card flex flex-wrap items-center gap-x-10 gap-y-5 p-5 sm:p-6">
        <div>
          <p className="caption mb-1 text-muted">Marks</p>
          <p className="font-display text-display font-semibold num" aria-label={`${score} out of ${max} marks`}>
            <ScoreCount value={score} />
            <span className="text-[24px] text-muted">/{max}</span>
          </p>
          <p className="caption mt-1 text-muted num">
            {p}% · {marksLabel(a.scoring)}
          </p>
        </div>
        <dl className={`grid min-w-0 flex-1 basis-[300px] grid-cols-2 gap-x-6 gap-y-4 ${tally.partial ? 'sm:grid-cols-5' : 'sm:grid-cols-4'}`}>
          <Stat
            icon={<CheckIcon size={14} weight="bold" className="text-correct" />}
            label="Correct"
            value={tally.correct}
            sub={n ? `${pct(tally.correct, n)}% of questions` : undefined}
          />
          {tally.partial > 0 && (
            <Stat icon={<CircleHalfIcon size={14} weight="bold" className="text-accent" />} label="Partial" value={tally.partial} sub="part marks" />
          )}
          <Stat icon={<XIcon size={14} weight="bold" className="text-wrong" />} label="Wrong" value={tally.wrong} />
          <Stat icon={<MinusIcon size={14} weight="bold" className="text-muted" />} label="Skipped" value={tally.skipped} />
          <Stat
            icon={<ClockIcon size={14} weight="bold" className="text-muted" />}
            label="Time taken"
            value={duration(tookCapped * 1000)}
            sub={n && answeredTime ? `${qtime(answeredTime / n)} per question` : undefined}
          />
        </dl>
        {sections.length > 0 && (
          <div className="flex w-full flex-wrap gap-2 border-t border-line pt-4">
            {sections.map((x) => (
              <span key={x.id} className="chip h-7 px-3 text-label">
                {exam.sectionName(x.id)}{' '}
                <span className="font-semibold text-ink num">
                  {x.score}/{x.max}
                </span>
              </span>
            ))}
          </div>
        )}
      </section>

      <ChapterTable rows={rows} subject={a.subject === 'all' ? null : a.subject} />

      <ReviewList rows={rows} median={median} />

      {chaptersPracticed.length > 0 && a.subject !== 'all' && (
        <div className="mt-8 flex flex-wrap items-center justify-between gap-3 rounded-[14px] border border-line px-5 py-4">
          <p className="text-muted">
            Missed questions came from {chaptersPracticed.length === 1 ? `one ${exam.labels.chapter.toLowerCase()}` : `${chaptersPracticed.length} ${exam.labels.chapter_plural.toLowerCase()}`}.
          </p>
          <Link
            to={`/practice/${a.subject}?mode=chapter&practice=1&chapters=${encodeURIComponent(chaptersPracticed.join(','))}`}
            className="btn btn-secondary btn-sm"
          >
            Practise those {exam.labels.chapter_plural.toLowerCase()} <ArrowRightIcon size={14} aria-hidden />
          </Link>
        </div>
      )}
    </div>
  )
}

function Stat({ icon, label, value, sub }: { icon: React.ReactNode; label: string; value: React.ReactNode; sub?: string }) {
  return (
    <div>
      <dt className="caption flex items-center gap-1.5 text-muted">
        <span aria-hidden>{icon}</span>
        {label}
      </dt>
      <dd className="mt-0.5 font-display text-stat font-semibold num">{value}</dd>
      {sub && <dd className="caption text-muted">{sub}</dd>}
    </div>
  )
}

const ChapterTable = memo(function ChapterTable({ rows, subject }: { rows: Row[]; subject: SubjectId | null }) {
  const exam = useExam()
  const groups = useMemo(() => {
    const m = new Map<string, { key: string; subject: SubjectId; chapter: string; name: string; n: number; c: number; p: number; w: number; t: number }>()
    for (const r of rows) {
      if (r.status === 'skipped') continue
      const key = r.q.subject + '/' + r.q.chapter
      let g = m.get(key)
      if (!g) {
        g = { key, subject: r.q.subject, chapter: r.q.chapter, name: r.q.chapter_name, n: 0, c: 0, p: 0, w: 0, t: 0 }
        m.set(key, g)
      }
      g.n++
      g.t += r.time
      if (r.status === 'correct') g.c++
      if (r.status === 'partial') g.p++
      if (r.status === 'wrong') g.w++
    }
    // Skipped questions join a chapter that has an answer. A chapter where everything was skipped has nothing to show, as before.
    for (const r of rows) {
      const g = r.status === 'skipped' ? m.get(r.q.subject + '/' + r.q.chapter) : undefined
      if (g) {
        g.n++
        g.t += r.time
      }
    }
    return [...m.values()].sort((a, b) => a.c / a.n - b.c / b.n || b.n - a.n)
  }, [rows])
  const anyPartial = groups.some((g) => g.p > 0)

  return (
    <section aria-labelledby="ch-h" className="mt-8">
      <div className="mb-3 flex flex-wrap items-baseline justify-between gap-2">
        <h2 id="ch-h" className="text-h2">
          By {exam.labels.chapter.toLowerCase()}
        </h2>
        <p className="caption flex items-center gap-3 text-muted" aria-hidden>
          <span className="flex items-center gap-1.5">
            <span className="h-2 w-3 rounded-sm bg-correct" /> correct
          </span>
          {anyPartial && (
            <span className="flex items-center gap-1.5">
              <span className="h-2 w-3 rounded-sm bg-correct/40" /> partial
            </span>
          )}
          <span className="flex items-center gap-1.5">
            <span className="h-2 w-3 rounded-sm bg-wrong" /> wrong
          </span>
          <span className="flex items-center gap-1.5">
            <span className="h-2 w-3 rounded-sm bg-line" /> skipped
          </span>
        </p>
      </div>
      <div className="card overflow-hidden">
        <table className="w-full border-collapse text-left">
          <thead className="caption text-muted">
            <tr className="border-b border-line">
              <th scope="col" className="px-4 py-2.5 font-medium">
                {exam.labels.chapter}
              </th>
              <th scope="col" className="w-[30%] px-2 py-2.5 font-medium max-sm:hidden">
                <span className="sr-only">Breakdown</span>
              </th>
              <th scope="col" className="px-2 py-2.5 text-right font-medium">
                Score
              </th>
              <th scope="col" className="px-2 py-2.5 text-right font-medium max-md:hidden">
                Avg time
              </th>
              <th scope="col" className="w-10 px-2 py-2.5">
                <span className="sr-only">Practise</span>
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-line">
            {groups.map((g) => (
              <tr key={g.key} className="group">
                <th scope="row" className="px-4 py-2.5 font-medium">
                  <span className="flex items-center gap-2">
                    {!subject && <SubjectChip subject={g.subject} short />}
                    <span className="min-w-0">{g.name}</span>
                  </span>
                </th>
                <td className="px-2 py-2.5 max-sm:hidden">
                  <div className="flex h-2 overflow-hidden rounded-full bg-line" aria-hidden>
                    <span className="bg-correct" style={{ width: `${(g.c / g.n) * 100}%` }} />
                    <span className="bg-correct/40" style={{ width: `${(g.p / g.n) * 100}%` }} />
                    <span className="bg-wrong" style={{ width: `${(g.w / g.n) * 100}%` }} />
                  </div>
                </td>
                <td className="px-2 py-2.5 text-right whitespace-nowrap num">
                  <span className="font-semibold">{g.c}</span>
                  <span className="text-muted">/{g.n}</span>
                  <span className="caption ml-2 inline-block w-9 text-muted">{Math.round((g.c / g.n) * 100)}%</span>
                </td>
                <td className="px-2 py-2.5 text-right text-muted num max-md:hidden">{qtime(g.t / g.n)}</td>
                <td className="px-2 py-1.5 text-right">
                  <Link
                    to={`/practice/${g.subject}?mode=chapter&practice=1&chapters=${encodeURIComponent(g.chapter)}`}
                    className="btn btn-ghost btn-icon btn-sm text-muted"
                    aria-label={`Practise ${g.name}`}
                    title={`Practise ${g.name}`}
                  >
                    <ArrowRightIcon size={16} />
                  </Link>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
})

const ReviewList = memo(function ReviewList({ rows, median }: { rows: Row[]; median: number }) {
  const [filter, setFilter] = useState<Filter>('all')
  const [open, setOpen] = useState<Set<number>>(new Set())
  const [report, setReport] = useState<Row | null>(null)

  const slow = useCallback((r: Row) => median > 0 && r.time > median, [median])
  const tests = useMemo<Record<Filter, (r: Row) => boolean>>(
    () => ({
      all: () => true,
      wrong: (r) => r.status === 'wrong' || r.status === 'partial',
      skipped: (r) => r.status === 'skipped',
      marked: (r) => !!r.r?.marked,
      slow,
    }),
    [slow],
  )
  const list = useMemo(() => rows.filter(tests[filter]), [rows, tests, filter])
  const totals = useMemo(() => {
    const t: Record<Filter, number> = { all: rows.length, wrong: 0, skipped: 0, marked: 0, slow: 0 }
    for (const r of rows) {
      if (tests.wrong(r)) t.wrong++
      if (tests.skipped(r)) t.skipped++
      if (tests.marked(r)) t.marked++
      if (tests.slow(r)) t.slow++
    }
    return t
  }, [rows, tests])
  const chips: { f: Filter; label: string; hint?: string }[] = [
    { f: 'all', label: 'All' },
    { f: 'wrong', label: 'Wrong', hint: 'Answers that did not earn full marks' },
    { f: 'skipped', label: 'Skipped' },
    { f: 'marked', label: 'Marked' },
    { f: 'slow', label: 'Slow', hint: `Took longer than your median of ${qtime(median)}` },
  ]
  const toggle = useCallback((i: number) => {
    setOpen((s) => {
      const n = new Set(s)
      if (n.has(i)) n.delete(i)
      else n.add(i)
      return n
    })
  }, [])

  return (
    <section aria-labelledby="rev-h" className="mt-8">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <h2 id="rev-h" className="text-h2">
          Review
        </h2>
        <div role="group" aria-label="Filter questions" className="flex flex-wrap gap-1.5">
          {chips.map((c) => {
            const on = filter === c.f
            return (
              <button
                key={c.f}
                type="button"
                aria-pressed={on}
                onClick={() => setFilter(c.f)}
                title={c.hint}
                className={`inline-flex h-8 items-center gap-1.5 rounded-full border px-3 text-label transition-colors duration-100 ${
                  on ? 'border-accent bg-accent-tint text-ink' : 'border-line-strong text-muted hover:text-ink'
                }`}
              >
                {c.label} <span className="font-normal num">{totals[c.f]}</span>
              </button>
            )
          })}
        </div>
      </div>

      {list.length === 0 ? (
        <EmptyState title="Nothing here">
          {filter === 'wrong'
            ? 'No answers lost marks in this test.'
            : filter === 'skipped'
              ? 'You answered every question.'
              : filter === 'marked'
                ? 'No questions were marked for review.'
                : 'No timing data for this test.'}
        </EmptyState>
      ) : (
        <ul className="card divide-y divide-line overflow-hidden">
          {list.map((row) => (
            <ReviewRow
              key={row.q.id}
              row={row}
              open={open.has(row.i)}
              onToggle={toggle}
              slow={slow(row)}
              onReport={setReport}
            />
          ))}
        </ul>
      )}
      {report && (
        <ReportDialog
          qid={report.q.id}
          label={`Q${report.i + 1}${report.q.source_label ? ` · ${report.q.source_label}` : ''}`}
          open
          onClose={() => setReport(null)}
        />
      )}
    </section>
  )
})
