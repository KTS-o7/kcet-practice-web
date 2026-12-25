import type { Attempt } from './types'

export const LETTERS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ'

/** mm:ss up to 99:59 (a 70-minute paper reads 69:59), h:mm:ss beyond. */
export function clock(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds))
  const sec = String(s % 60).padStart(2, '0')
  if (s < 100 * 60) return `${String(Math.floor(s / 60)).padStart(2, '0')}:${sec}`
  const h = Math.floor(s / 3600)
  const m = String(Math.floor((s % 3600) / 60)).padStart(2, '0')
  return `${h}:${m}:${sec}`
}

/** "1 h 20 min", "12 min", "45 s" */
export function duration(ms: number): string {
  const s = Math.round(ms / 1000)
  if (s < 60) return `${s} s`
  const m = Math.round(s / 60)
  if (m < 60) return `${m} min`
  const h = Math.floor(m / 60)
  const rm = m % 60
  return rm ? `${h} h ${rm} min` : `${h} h`
}

/** Short per-question time: "48 s", "2 m 05 s" */
export function qtime(ms: number): string {
  const s = Math.round(ms / 1000)
  if (s < 60) return `${s} s`
  return `${Math.floor(s / 60)} m ${String(s % 60).padStart(2, '0')} s`
}

/** Marks with an explicit sign: "+2", "−0.25", "0". */
export function marks(n: number): string {
  const v = Math.round(n * 100) / 100
  if (v === 0) return '0'
  return (v < 0 ? '−' : '+') + String(Math.abs(v))
}

const atFmt = new Intl.DateTimeFormat('en-IN', { hour: 'numeric', minute: '2-digit' })

/** "10:42 am" — a moment in server time, for section windows. */
export function timeAt(unix: number): string {
  return atFmt.format(new Date(unix * 1000)).toLowerCase()
}

export function minutesLabel(seconds: number): string {
  if (seconds <= 0) return 'Untimed'
  if (seconds < 60) return `${seconds} s`
  if (seconds % 60) return `${minutesLabel(seconds - (seconds % 60))} ${seconds % 60} s`
  const m = seconds / 60
  if (m < 120) return `${m} min`
  const h = Math.floor(m / 60)
  const rm = m % 60
  return rm ? `${h} h ${rm} min` : `${h} h`
}

export function pct(n: number, d: number): number | null {
  if (!d) return null
  return Math.round((n / d) * 100)
}

const dayFmt = new Intl.DateTimeFormat('en-IN', { day: 'numeric', month: 'short' })
const dayYearFmt = new Intl.DateTimeFormat('en-IN', { day: 'numeric', month: 'short', year: 'numeric' })
const timeFmt = new Intl.DateTimeFormat('en-IN', { hour: 'numeric', minute: '2-digit' })
const longDayFmt = new Intl.DateTimeFormat('en-IN', { weekday: 'long', day: 'numeric', month: 'long' })

export function startOfDay(d: Date): number {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()
}

/** "Today, 7:40 pm" / "Yesterday" / "3 Nov" */
export function relDay(unix: number, withTime = false): string {
  const d = new Date(unix * 1000)
  const today = startOfDay(new Date())
  const diff = Math.round((today - startOfDay(d)) / 86_400_000)
  const t = withTime ? `, ${timeFmt.format(d).toLowerCase()}` : ''
  if (diff === 0) return `Today${t}`
  if (diff === 1) return `Yesterday${t}`
  if (d.getFullYear() !== new Date().getFullYear()) return dayYearFmt.format(d)
  return dayFmt.format(d) + t
}

export function longToday(): string {
  return longDayFmt.format(new Date())
}

export function shortDate(d: Date): string {
  return dayFmt.format(d)
}

export function dateKey(d: Date): string {
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

export function greeting(): string {
  const h = new Date().getHours()
  if (h < 5) return 'Late night'
  if (h < 12) return 'Good morning'
  if (h < 17) return 'Good afternoon'
  return 'Good evening'
}

export function plural(n: number, one: string, many = one + 's'): string {
  return `${n} ${n === 1 ? one : many}`
}

/** Unfinished = not submitted and either untimed or still before the deadline. */
export function isLive(a: Attempt, nowS = Date.now() / 1000): boolean {
  return a.submitted_at == null && (a.duration_s === 0 || a.started_at + a.duration_s > nowS)
}

/** Setup URL that recreates a similar attempt. */
export function retakeHref(a: Attempt, chapters = a.chapters): string {
  const p = new URLSearchParams()
  p.set('mode', a.mode)
  if (a.practice) p.set('practice', '1')
  if (a.duration_s > 0) p.set('timed', '1')
  if (a.include_oos) p.set('oos', '1')
  if (a.mode === 'year' && a.paper) p.set('paper', a.paper)
  if (a.mode === 'quick' || a.mode === 'chapter') p.set('count', String(a.total))
  if (chapters?.length) p.set('chapters', chapters.join(','))
  const subject = a.subject === 'all' || a.mode === 'full' ? 'all' : a.subject
  return `/practice/${subject}?${p.toString()}`
}
