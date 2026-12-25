import type { Question } from './types'

export interface SectionWindow {
  subject: string
  starts_at: number
  ends_at: number
}

export interface WindowState {
  /** The section that can be answered right now. */
  open: SectionWindow | null
  /** The next section to open, if there is one. */
  next: SectionWindow | null
  /** Every window has ended. */
  over: boolean
}

/**
 * Which section is open at a moment in server time. A section is answerable from
 * its start up to its end; the server's ten-second grace is for saves already in
 * flight, so the runner freezes at the end.
 */
export function windowState(windows: readonly SectionWindow[] | undefined, nowSec: number): WindowState {
  if (!windows?.length) return { open: null, next: null, over: false }
  const sorted = [...windows].sort((a, b) => a.starts_at - b.starts_at)
  const open = sorted.find((w) => w.starts_at <= nowSec && nowSec < w.ends_at) ?? null
  const next = sorted.find((w) => w.starts_at > nowSec) ?? null
  return { open, next, over: !open && !next }
}

/** First question of a section in this attempt, or -1 when it has none. */
export function firstIndexOf(questions: readonly Question[], subject: string): number {
  return questions.findIndex((q) => q.subject === subject)
}

/** One line for the learner: which section is open, and when the next one opens. */
export function windowLine(
  state: WindowState,
  nameOf: (subject: string) => string,
  at: (unixSeconds: number) => string,
): string {
  if (state.open && state.next) return `${nameOf(state.open.subject)} is open · ${nameOf(state.next.subject)} opens at ${at(state.next.starts_at)}.`
  if (state.open) return `${nameOf(state.open.subject)} is open until ${at(state.open.ends_at)}.`
  if (state.next) return `${nameOf(state.next.subject)} opens at ${at(state.next.starts_at)}.`
  return 'Every section has closed.'
}

/** Why the section on screen cannot be answered, or null when it can. */
export function lockedLine(
  windows: readonly SectionWindow[] | undefined,
  state: WindowState,
  subject: string,
  nameOf: (subject: string) => string,
  at: (unixSeconds: number) => string,
): string | null {
  if (!windows?.length || state.open?.subject === subject) return null
  if (state.next?.subject === subject) return `${nameOf(subject)} opens at ${at(state.next.starts_at)} — you can read it, but not answer it yet.`
  return `${nameOf(subject)} has closed — you can read it, but answers can no longer be saved.`
}
