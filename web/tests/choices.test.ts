import { expect, test } from 'bun:test'
import {
  acceptedOf,
  answeredInPart,
  choiceList,
  isAnswered,
  normalizeChoices,
  optionIndexForKey,
  optionLabel,
  outcomeLine,
  outcomeOf,
  sameChoices,
  toggleChoice,
} from '../src/lib/choices'
import type { Question, ReviewItem } from '../src/lib/types'

const q = (over: Partial<Question> = {}): Question =>
  ({
    id: 'q1',
    subject: 'physics',
    chapter: 'ch',
    chapter_name: 'Chapter',
    stem: 'Stem',
    options: ['a', 'b', 'c', 'd'],
    images: null,
    source_label: '',
    selection: 'single',
    scoring: { correct: 1, wrong: 0 },
    ...over,
  }) as Question

const rv = (over: Partial<ReviewItem> = {}): ReviewItem => ({ qid: 'q1', answer: 1, accepted: [1], correct: false, choices: [0], marks: 0, ...over })

test('single selection replaces the answer, multiple selection toggles and keeps option order', () => {
  expect(toggleChoice(null, 2, 'single', 4)).toEqual([2])
  expect(toggleChoice([2], 0, 'single', 4)).toEqual([0])
  expect(toggleChoice([0], 0, 'single', 4)).toEqual([0])
  expect(toggleChoice(null, 3, 'multiple', 4)).toEqual([3])
  expect(toggleChoice([3], 3, 'multiple', 4)).toEqual([])
  expect(toggleChoice([3, 1], 2, 'multiple', 26)).toEqual([1, 2, 3])
  // an option outside the question never enters the selection
  expect(toggleChoice([1], 4, 'multiple', 4)).toEqual([1])
  expect(toggleChoice([1], -1, 'multiple', 4)).toEqual([1])
})

test('choices are normalised and compared by content', () => {
  expect(normalizeChoices([3, 1, 3, 9, -2], 4)).toEqual([1, 3])
  expect(normalizeChoices(null, 4)).toEqual([])
  expect(sameChoices([1, 2], [1, 2])).toBe(true)
  expect(sameChoices([1, 2], [2, 1])).toBe(false)
  expect(sameChoices(null, [])).toBe(true)
  expect(isAnswered({ choices: [] })).toBe(false)
  expect(isAnswered({ choices: null })).toBe(false)
  expect(isAnswered({ choices: [0] })).toBe(true)
  expect(isAnswered(undefined)).toBe(false)
})

test('options are labelled A to Z and every shortcut stays inside the question', () => {
  expect(optionLabel(0)).toBe('A')
  expect(optionLabel(25)).toBe('Z')
  expect(choiceList([2, 0])).toBe('C, A')
  expect(optionIndexForKey('1', 26)).toBe(0)
  expect(optionIndexForKey('9', 26)).toBe(8)
  expect(optionIndexForKey('9', 4)).toBeNull()
  expect(optionIndexForKey('a', 26)).toBe(0)
  expect(optionIndexForKey('z', 26)).toBe(25)
  expect(optionIndexForKey('Z', 26)).toBe(25)
  expect(optionIndexForKey('d', 4)).toBe(3)
  expect(optionIndexForKey('e', 4)).toBeNull()
  expect(optionIndexForKey('0', 26)).toBeNull()
  expect(optionIndexForKey('Enter', 26)).toBeNull()
  expect(optionIndexForKey('l', 12)).toBe(11)
  expect(optionIndexForKey('m', 12)).toBeNull()
})

test('only full marks count as correct, part marks are their own outcome', () => {
  expect(outcomeOf(null, rv())).toBe('skipped')
  expect(outcomeOf({ choices: [] }, rv({ marks: 4 }))).toBe('skipped')
  expect(outcomeOf({ choices: [1] }, rv({ correct: true, marks: 1 }))).toBe('correct')
  expect(outcomeOf({ choices: [1] }, rv({ correct: false, marks: 2 }))).toBe('partial')
  expect(outcomeOf({ choices: [0] }, rv({ correct: false, marks: 0 }))).toBe('wrong')
  expect(outcomeOf({ choices: [0] }, rv({ correct: false, marks: -0.25 }))).toBe('wrong')
  expect(outcomeOf({ choices: [0] }, undefined)).toBe('wrong')
})

test('the line under a finished question names the picks, the accepted options and the marks', () => {
  const multi = q({ selection: 'multiple', options: ['a', 'b', 'c', 'd'], scoring: { correct: 4, wrong: -1, partial: 2 } })
  expect(outcomeLine(multi, null, rv({ accepted: [1, 2], marks: 0 }))).toBe('Not answered — 0 marks. The accepted answers are B, C.')
  expect(outcomeLine(multi, { choices: [1, 2] }, rv({ accepted: [1, 2], correct: true, marks: 4 }))).toBe('You chose B, C — correct. +4')
  expect(outcomeLine(multi, { choices: [1] }, rv({ accepted: [1, 2], marks: 2 }))).toBe('You chose B; the accepted answers are B, C. Partial credit: +2 of +4.')
  expect(outcomeLine(multi, { choices: [0] }, rv({ accepted: [1, 2], marks: -1 }))).toBe('You chose A; the accepted answers are B, C. −1')
  expect(outcomeLine(q({ scoring: { correct: 1, wrong: 0 } }), { choices: [0] }, rv({ accepted: [1], marks: 0 }))).toBe('You chose A; the accepted answer is B. 0')
  // a single-selection question that accepts every option is a bonus
  expect(outcomeLine(q(), { choices: [3] }, rv({ answer: 0, accepted: [0, 1, 2, 3], correct: true, marks: 1 }))).toBe('Bonus question — every option earned the mark. +1')
  expect(acceptedOf(rv({ accepted: null, answer: 2 }))).toEqual([2])
  expect(acceptedOf(undefined)).toEqual([])
})

test('a limited part counts the other answered questions of the same part', () => {
  const part = (id: string, subject: string, subsection?: string) => q({ id, subject, subsection })
  const questions = [part('a1', 'physics', 'part-a'), part('a2', 'physics', 'part-a'), part('b1', 'physics', 'part-b'), part('c1', 'chemistry')]
  const answered = (choices: number[] | null) => ({ choices })
  const resp = { a2: answered([1]), b1: answered([0]), c1: answered(null) }
  expect(answeredInPart(questions, resp, questions[0])).toBe(1) // a2 only
  expect(answeredInPart(questions, resp, questions[2])).toBe(0) // its own part
  expect(answeredInPart(questions, {}, questions[0])).toBe(0)
  expect(answeredInPart([q()], { q1: answered([2]) }, q())).toBe(0) // never counts itself
})
