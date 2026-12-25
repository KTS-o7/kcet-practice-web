import { expect, test } from 'bun:test'
import { examPlan, secondsForYear, sectionTests } from '../src/lib/paper'
import { minutesLabel, retakeHref } from '../src/lib/format'
import type { Attempt, Meta } from '../src/lib/types'

const meta = {
  exam: {
    sections: [
      { id: 'a', name: 'First', subsections: [{ id: 'x', name: 'All', questions: 2 }, { id: 'y', name: 'Choice', questions: 4, answer_limit: 2 }] },
      { id: 'b', name: 'Second', paper: { questions: 3, duration_s: 151 } },
      { id: 'c', name: 'Empty' },
    ],
    paper: { questions: 6, duration_s: 600 },
    features: { out_of_syllabus: true },
  },
  subjects: [
    { id: 'a', count: 11, subsections: [{ id: 'x', count: 1, out_of_syllabus: 1 }, { id: 'y', count: 10, out_of_syllabus: 0 }] },
    { id: 'b', count: 2 },
    { id: 'c', count: 0 },
  ],
} as Meta

test('respect subsection quotas, optional choices, paper overrides and sparse banks', () => {
  const plan = examPlan(meta, false)
  expect(plan.count).toBe(7)
  expect(plan.answerable).toBe(5)
  expect(plan.seconds).toBe(751)
  expect(examPlan(meta, true).count).toBe(8)
  expect(secondsForYear({ questions: 3, duration_s: 151 }, 2)).toBe(100)
  expect(secondsForYear({ questions: 60, duration_s: 10 }, 1)).toBe(1)
  expect(minutesLabel(29)).toBe('29 s')
  expect(minutesLabel(151)).toBe('2 min 31 s')
})

test('full paper sections appear in the right score trend and preserve negative marks', () => {
  const a = { subject: 'all', score: 9, total: 7, max_score: 20, section_scores: { b: { score: -1, max_score: 8, total: 2 } } } as unknown as Attempt
  expect(sectionTests([a], 'b')[0]).toMatchObject({ score: -1, max_score: 8, total: 2 })
  expect(sectionTests([a], 'c')).toHaveLength(0)
})

test('retake preserves the exact paper, chapter selection, practice, timer and syllabus preference', () => {
  const a = { subject: 'b', mode: 'year', practice: true, duration_s: 151, paper: 'old-b', include_oos: true } as Attempt
  const params = new URL(retakeHref(a), 'https://example.org').searchParams
  expect(Object.fromEntries(params)).toMatchObject({ mode: 'year', practice: '1', paper: 'old-b', timed: '1', oos: '1' })
  const chapter = { ...a, mode: 'chapter', total: 2, chapters: ['one', 'two'] } as Attempt
  const qp = new URL(retakeHref(chapter), 'https://example.org').searchParams
  expect(qp.get('chapters')).toBe('one,two')
  expect(qp.has('paper')).toBe(false)
})
