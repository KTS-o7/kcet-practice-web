import { expect, test } from 'bun:test'
import { firstIndexOf, lockedLine, windowLine, windowState, type SectionWindow } from '../src/lib/windows'
import type { Question } from '../src/lib/types'

const windows: SectionWindow[] = [
  { subject: 'physics', starts_at: 100, ends_at: 200 },
  { subject: 'chemistry', starts_at: 200, ends_at: 300 },
  { subject: 'maths', starts_at: 300, ends_at: 400 },
]
const name = (s: string) => s[0].toUpperCase() + s.slice(1)
const at = (unix: number) => `${unix}s`

test('a section is open from its start up to its end, and the next one is announced', () => {
  expect(windowState(windows, 99)).toEqual({ open: null, next: windows[0], over: false })
  expect(windowState(windows, 100).open).toEqual(windows[0])
  expect(windowState(windows, 199).open).toEqual(windows[0])
  expect(windowState(windows, 200).open).toEqual(windows[1])
  expect(windowState(windows, 400)).toEqual({ open: null, next: null, over: true })
  // no windows: nothing is locked and nothing is announced
  expect(windowState(undefined, 150)).toEqual({ open: null, next: null, over: false })
  expect(windowState([], 150)).toEqual({ open: null, next: null, over: false })
  // an unordered profile still resolves in time order
  expect(windowState([windows[2], windows[0]], 150).next).toEqual(windows[2])
})

test('the learner is told which section is open and when the next one opens', () => {
  expect(windowLine(windowState(windows, 150), name, at)).toBe('Physics is open · Chemistry opens at 200s.')
  expect(windowLine(windowState(windows, 350), name, at)).toBe('Maths is open until 400s.')
  expect(windowLine(windowState(windows, 99), name, at)).toBe('Physics opens at 100s.')
  expect(windowLine(windowState(windows, 400), name, at)).toBe('Every section has closed.')
})

test('a section that is not open says why, and an untimed test never says it', () => {
  expect(lockedLine(windows, windowState(windows, 150), 'physics', name, at)).toBeNull()
  expect(lockedLine(windows, windowState(windows, 150), 'chemistry', name, at)).toBe('Chemistry opens at 200s — you can read it, but not answer it yet.')
  expect(lockedLine(windows, windowState(windows, 250), 'physics', name, at)).toBe('Physics has closed — you can read it, but answers can no longer be saved.')
  expect(lockedLine(undefined, windowState(undefined, 150), 'physics', name, at)).toBeNull()
})

test('the runner resumes in the first question of the open section', () => {
  const questions = [
    { subject: 'physics' },
    { subject: 'physics' },
    { subject: 'chemistry' },
  ] as Question[]
  expect(firstIndexOf(questions, 'physics')).toBe(0)
  expect(firstIndexOf(questions, 'chemistry')).toBe(2)
  expect(firstIndexOf(questions, 'maths')).toBe(-1)
})
