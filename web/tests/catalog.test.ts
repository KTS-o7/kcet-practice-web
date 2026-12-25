import { describe, expect, test } from 'bun:test'
import { chooseExam, scopedHref, readPreference, savePreference } from '../src/lib/catalog'

const one = { id: 'alpha', name: 'Alpha', full_label: 'Full Alpha' }
const two = { id: 'beta', name: 'Beta', full_label: 'Full Beta' }
const both = [one, two]

describe('exam choice', () => {
  test('opens a sole exam and never silently picks the first of several', () => {
    expect(chooseExam([one], null, null)).toEqual(one)
    expect(chooseExam(both, null, null)).toBeUndefined()
    expect(chooseExam(both, null, 'retired')).toBeUndefined()
    expect(chooseExam(both, null, two.id)).toEqual(two)
  })
  test('an explicit link wins and an unavailable exam cannot silently turn into another one', () => {
    expect(chooseExam(both, one.id, two.id)).toEqual(one)
    expect(chooseExam(both, 'retired', two.id)).toBeUndefined()
    expect(chooseExam([one], two.id, one.id)).toBeUndefined()
  })
  test('scoped links keep setup parameters and fragments, replacing any previous choice', () => {
    expect(scopedHref('/practice/s?mode=chapter&chapters=one%2Ctwo', 'beta')).toBe('/practice/s?mode=chapter&chapters=one%2Ctwo&exam=beta')
    expect(scopedHref('/account?exam=alpha#recovery', 'beta')).toBe('/account?exam=beta#recovery')
    expect(scopedHref('/history')).toBe('/history')
  })
  test('stores a choice per user and survives denied storage', () => {
    const values = new Map<string, string>()
    const storage = { getItem: (k: string) => values.get(k) ?? null, setItem: (k: string, v: string) => values.set(k,v) }
    savePreference(1, 'alpha', storage)
    expect(readPreference(1, storage)).toBe('alpha')
    expect(readPreference(2, storage)).toBeNull()
    const deny = () => { throw Error('blocked') }
    expect(readPreference(1, { getItem: deny })).toBeNull()
    expect(() => savePreference(1, 'beta', { setItem: deny })).not.toThrow()
  })
})
