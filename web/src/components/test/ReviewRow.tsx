import { CaretDownIcon, CheckIcon, CircleHalfIcon, FlagIcon, MinusIcon, XIcon } from '@phosphor-icons/react'
import { memo, useEffect, useRef, useState } from 'react'
import { acceptedOf, outcomeLine, type Outcome } from '../../lib/choices'
import { marks, qtime } from '../../lib/format'
import type { Question, ResponseRow, ReviewItem } from '../../lib/types'
import { MdBlock, MdInline } from '../Md'
import { QuestionImages } from '../QuestionImages'
import { OptionCard, type OptionState } from './OptionCard'
import { TypedAnswer } from './TypedAnswer'

export interface Row {
  i: number
  q: Question
  r?: ResponseRow
  rv?: ReviewItem
  status: Outcome
  time: number
  marks: number
}

// One observer for the whole list. A row renders its math once it comes near the
// viewport, so a 180-question review never renders every stem at once.
let observer: IntersectionObserver | null = null
const waiting = new WeakMap<Element, () => void>()

function whenNear(el: Element, onNear: () => void): () => void {
  if (typeof IntersectionObserver === 'undefined') {
    onNear()
    return () => {}
  }
  observer ??= new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue
        const done = waiting.get(entry.target)
        waiting.delete(entry.target)
        observer?.unobserve(entry.target)
        done?.()
      }
    },
    { rootMargin: '600px 0px' },
  )
  waiting.set(el, onNear)
  observer.observe(el)
  return () => {
    waiting.delete(el)
    observer?.unobserve(el)
  }
}

function useNearViewport() {
  const ref = useRef<HTMLLIElement>(null)
  const [near, setNear] = useState(false)
  useEffect(() => {
    const el = ref.current
    return el ? whenNear(el, () => setNear(true)) : undefined
  }, [])
  return [ref, near] as const
}

const statusUi: Record<Outcome, { label: string; icon: React.ReactNode; cls: string }> = {
  correct: { label: 'Correct', icon: <CheckIcon size={14} weight="bold" />, cls: 'text-correct bg-correct-tint' },
  partial: { label: 'Partial', icon: <CircleHalfIcon size={14} weight="bold" />, cls: 'text-ink bg-accent-tint' },
  wrong: { label: 'Wrong', icon: <XIcon size={14} weight="bold" />, cls: 'text-wrong bg-wrong-tint' },
  skipped: { label: 'Skipped', icon: <MinusIcon size={14} weight="bold" />, cls: 'text-muted bg-paper border border-line' },
}

export const ReviewRow = memo(function ReviewRow({
  row,
  open,
  onToggle,
  slow,
  onReport,
}: {
  row: Row
  open: boolean
  onToggle: (i: number) => void
  slow: boolean
  onReport: (row: Row) => void
}) {
  const { q, r, rv, status } = row
  const [ref, near] = useNearViewport()
  const ui = statusUi[status]
  const choices = r?.choices ?? []
  const accepted = acceptedOf(rv)
  const stateOf = (i: number): OptionState => {
    const isAns = accepted.includes(i)
    const picked = choices.includes(i)
    if (picked && isAns) return 'correct-picked'
    if (picked) return 'wrong-picked'
    if (isAns) return 'correct'
    return 'dim'
  }
  const panelId = `rev-${q.id}`
  const excerpt = q.stem.split('\n')[0]
  return (
    <li ref={ref} className="review-row">
      <button
        type="button"
        onClick={() => onToggle(row.i)}
        aria-expanded={open}
        aria-controls={panelId}
        className="flex min-h-14 w-full items-center gap-3 px-4 py-2.5 text-left transition-colors duration-100 hover:bg-raised focus-visible:outline-offset-[-2px]"
      >
        <span className="w-8 shrink-0 font-mono text-[13px] text-muted num">Q{row.i + 1}</span>
        <span className={`inline-flex h-6 shrink-0 items-center gap-1.5 rounded-full px-2 text-caption font-semibold ${ui.cls}`}>
          {ui.icon}
          <span className="max-sm:sr-only">{ui.label}</span>
          <span className="font-mono num">{marks(row.marks)}</span>
        </span>
        <span className="min-w-0 flex-1 truncate text-muted [&_.katex]:text-ink">{near ? <MdInline text={excerpt} /> : excerpt}</span>
        {r?.marked && <FlagIcon size={14} weight="fill" className="shrink-0 text-marked" aria-label="Marked" />}
        <span className={`caption w-16 shrink-0 text-right num ${slow ? 'font-semibold text-ink' : 'text-muted'}`}>
          {row.time ? qtime(row.time) : '—'}
        </span>
        <CaretDownIcon size={14} aria-hidden className={`shrink-0 text-muted transition-transform duration-150 ${open ? 'rotate-180' : ''}`} />
      </button>
      {open && (
        <div id={panelId} className="fade-in border-t border-line bg-paper/60 px-4 pt-4 pb-5 sm:px-6">
          <p className="caption mb-2 flex flex-wrap gap-x-2 text-muted">
            <span>{q.chapter_name}</span>
            {q.source_label && <span>· {q.source_label}</span>}
            <span>
              · {row.time ? `${qtime(row.time)} on this question` : 'no time recorded'}
              {slow ? ' (slower than your median)' : ''}
            </span>
          </p>
          <MdBlock text={q.stem} className="max-w-[72ch] text-question font-[450]" />
          <QuestionImages images={q.images} compact />
          <div className="mt-4 max-w-[72ch] space-y-2">
            {q.selection === 'typed' ? (
              <TypedAnswer text={r?.text ?? ''} rv={rv} />
            ) : (
              q.options.map((o, i) => <OptionCard key={i} index={i} text={o} state={stateOf(i)} compact />)
            )}
          </div>
          {rv?.explanation && <p className="mt-4 max-w-[72ch]"><strong>Explanation</strong> · {rv.explanation}</p>}
          <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
            <p className="caption text-muted">{outcomeLine(q, r, rv)}</p>
            <button type="button" className="caption text-muted underline-offset-[3px] hover:text-ink hover:underline" onClick={() => onReport(row)}>
              Report a problem
            </button>
          </div>
        </div>
      )}
    </li>
  )
})
