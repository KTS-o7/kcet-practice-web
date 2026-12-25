import { useExam } from '../../lib/exam'
import { memo, useEffect, useState } from 'react'
import { clock, timeAt } from '../../lib/format'
import { windowLine, type WindowState } from '../../lib/windows'

/**
 * Which section is open, when the next one opens, and how long this one has left.
 * It ticks on its own, so the countdown never rerenders the runner.
 */
export const SectionNotice = memo(function SectionNotice({ state, skewMs }: { state: WindowState; skewMs: number }) {
  const exam = useExam()
  const [now, setNow] = useState(() => Date.now() + skewMs)
  useEffect(() => {
    const id = window.setInterval(() => {
      const n = Date.now() + skewMs
      setNow((prev) => (Math.floor(n / 1000) === Math.floor(prev / 1000) ? prev : n))
    }, 500)
    return () => window.clearInterval(id)
  }, [skewMs])
  const left = state.open ? Math.max(0, Math.ceil((state.open.ends_at * 1000 - now) / 1000)) : 0
  return (
    <>
      <span>{windowLine(state, exam.sectionName, timeAt)}</span>
      {state.open && (
        <span className="font-mono num text-ink">
          {clock(left)} left in this section
        </span>
      )}
    </>
  )
})
