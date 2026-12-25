import { expect, test } from 'bun:test'
import { clock, marks, minutesLabel, timeAt } from '../src/lib/format'

test('marks always carry their sign', () => {
  expect(marks(0)).toBe('0')
  expect(marks(-0)).toBe('0')
  expect(marks(1)).toBe('+1')
  expect(marks(4)).toBe('+4')
  expect(marks(-1)).toBe('−1')
  expect(marks(0.5)).toBe('+0.5')
  expect(marks(-0.25)).toBe('−0.25')
  expect(marks(2.5)).toBe('+2.5')
  expect(marks(0.1 + 0.2)).toBe('+0.3')
  expect(marks(32.5)).toBe('+32.5')
})

test('a section window is announced at a clock time', () => {
  expect(timeAt(Math.floor(Date.UTC(2026, 11, 25, 5, 12) / 1000))).toMatch(/^\d{1,2}:\d{2}\s?(am|pm)$/)
  expect(clock(0)).toBe('00:00')
  expect(clock(75)).toBe('01:15')
  expect(minutesLabel(0)).toBe('Untimed')
})
