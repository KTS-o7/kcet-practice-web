import { LETTERS, marks } from './format'
import type { Question, ResponseRow, ReviewItem, Selection } from './types'

/** The options a learner picked, in option order: no repeats, nothing outside the question. */
export function normalizeChoices(choices: readonly number[] | null | undefined, optionCount: number): number[] {
  const out: number[] = []
  for (const c of choices ?? []) {
    if (Number.isInteger(c) && c >= 0 && c < optionCount && !out.includes(c)) out.push(c)
  }
  return out.sort((a, b) => a - b)
}

/**
 * What a click or a shortcut does to the current selection. Single selection
 * replaces the answer; multiple selection toggles the option. Clearing is `[]`.
 */
export function toggleChoice(
  current: readonly number[] | null | undefined,
  index: number,
  selection: Selection,
  optionCount: number,
): number[] {
  const cur = normalizeChoices(current, optionCount)
  if (!Number.isInteger(index) || index < 0 || index >= optionCount) return cur
  if (selection === 'single') return [index]
  return cur.includes(index) ? cur.filter((c) => c !== index) : [...cur, index].sort((a, b) => a - b)
}

/** "A" to "Z" for the 2 to 26 options of a question. */
export function optionLabel(index: number): string {
  return LETTERS[index] ?? String(index + 1)
}

/**
 * The option a key picks: 1 to 9 and a to z, in option order.
 * Null when the key is not a shortcut or the question has no such option.
 */
export function optionIndexForKey(key: string, optionCount: number): number | null {
  if (key.length !== 1) return null
  let index = -1
  if (key >= '1' && key <= '9') index = Number(key) - 1
  else if (key >= 'a' && key <= 'z') index = key.charCodeAt(0) - 97
  else if (key >= 'A' && key <= 'Z') index = key.charCodeAt(0) - 65
  return index >= 0 && index < optionCount ? index : null
}

/** "A, C" — the chosen options, in option order. */
export function choiceList(choices: readonly number[] | null | undefined): string {
  return (choices ?? []).map(optionLabel).join(', ')
}

/** What a learner gave: options for a choice question, a number for a typed one. */
export type Answer = Pick<ResponseRow, 'choices' | 'text'>

/** The longest number the server takes. */
export const TYPED_MAX = 20

/**
 * The typed answer after a keystroke, or null when the text cannot become a number.
 * A lone "-" or "." is allowed while typing; `typedValue` keeps it from being saved.
 */
export function typing(raw: string): string | null {
  const text = raw.trim().replace('\u2212', '-')
  return text.length <= TYPED_MAX && /^-?\d*\.?\d*$/.test(text) ? text : null
}

/** The typed answer to save: empty until it holds a digit. */
export function typedValue(text: string | undefined): string {
  return text && /\d/.test(text) ? text : ''
}

/** A question counts as answered once it has at least one choice or a typed number. */
export function isAnswered(row: Answer | null | undefined): boolean {
  return !!row?.choices?.length || !!typedValue(row?.text)
}

/** How many other questions of the same part are answered, for "answer any K of N". */
export function answeredInPart(
  questions: readonly Question[],
  resp: Readonly<Record<string, Answer | undefined>>,
  q: Question,
): number {
  const part = q.subsection ?? ''
  let n = 0
  for (const other of questions) {
    if (other.id !== q.id && other.subject === q.subject && (other.subsection ?? '') === part && isAnswered(resp[other.id])) n++
  }
  return n
}

/** Same options picked, in the same order. */
export function sameChoices(a: readonly number[] | null | undefined, b: readonly number[] | null | undefined): boolean {
  const left = a ?? []
  const right = b ?? []
  return left.length === right.length && left.every((c, i) => c === right[i])
}

/** The options the server accepts, falling back to the single keyed answer. */
export function acceptedOf(rv: ReviewItem | undefined): number[] {
  if (!rv) return []
  return rv.accepted?.length ? rv.accepted : [rv.answer]
}

export type Outcome = 'correct' | 'partial' | 'wrong' | 'skipped'

/**
 * How a finished question is classified. Only an answer that earned full marks
 * is correct; part marks are their own outcome, and a blank is always a skip.
 */
export function outcomeOf(given: Answer | null | undefined, rv: ReviewItem | undefined): Outcome {
  if (!isAnswered(given)) return 'skipped'
  if (rv?.correct) return 'correct'
  return (rv?.marks ?? 0) > 0 ? 'partial' : 'wrong'
}

/** One line under a finished question: what was picked, what is accepted, what it earned. */
export function outcomeLine(q: Question, given: Answer | null | undefined, rv: ReviewItem | undefined): string {
  if (q.selection === 'typed') {
    const key = (rv?.accepted_text ?? []).join(' or ')
    // Marks never follow a number directly: "the answer is 6. 0" reads as 6.0.
    if (!isAnswered(given)) return `Not answered (0 marks). The answer is ${key}.`
    const earned = `${marks(rv?.marks ?? 0)} marks`
    if (rv?.correct) return `You typed ${given?.text} — correct (${earned}).`
    return `You typed ${given?.text} — wrong (${earned}). The answer is ${key}.`
  }
  const choices = given?.choices
  const accepted = acceptedOf(rv)
  const key = accepted.map(optionLabel).join(', ')
  const answers = accepted.length > 1 ? `answers are ${key}` : `answer is ${key}`
  const earned = marks(rv?.marks ?? 0)
  if (!choices?.length) return `Not answered — 0 marks. The accepted ${answers}.`
  const picked = choiceList(choices)
  if (rv?.correct) {
    if (q.selection === 'single' && accepted.length === q.options.length) return `Bonus question — every option earned the mark. ${earned}`
    return `You chose ${picked} — correct. ${earned}`
  }
  if ((rv?.marks ?? 0) > 0) return `You chose ${picked}; the accepted ${answers}. Partial credit: ${earned} of ${marks(q.scoring.correct)}.`
  return `You chose ${picked}; the accepted ${answers}. ${earned}`
}
