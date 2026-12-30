import type { Attempt, Meta, PaperSpec, Scoring, Selection } from './types'

/** Preview the server's draw. A spare question in one part cannot fill another part. */
export function examPlan(meta: Meta, includeOOS: boolean) {
  const profile = meta.exam
  const available = (pool?: { count: number; out_of_syllabus: number }) =>
    (pool?.count ?? 0) + (includeOOS && profile.features.out_of_syllabus ? pool?.out_of_syllabus ?? 0 : 0)
  const sections = profile.sections.map(section => {
    const bank = meta.subjects.find(s => s.id === section.id)
    const config = section.paper ?? profile.paper
    const extra = includeOOS && profile.features.out_of_syllabus
      ? bank?.chapters?.reduce((sum, c) => sum + c.out_of_syllabus, 0) ?? 0 : 0
    const parts = (section.subsections ?? []).map(part => {
      const count = Math.min(part.questions, available(bank?.subsections?.find(s => s.id === part.id)))
      return { ...part, count, answerable: Math.min(count, part.answer_limit || count) }
    })
    const count = parts.length ? parts.reduce((n, p) => n + p.count, 0) : Math.min(config.questions, (bank?.count ?? 0) + extra)
    const answerable = parts.length ? parts.reduce((n, p) => n + p.answerable, 0) : count
    return { ...section, config, parts, count, answerable, seconds: count ? config.duration_s : 0 }
  })
  return {
    sections,
    count: sections.reduce((sum, s) => sum + s.count, 0),
    answerable: sections.reduce((sum, s) => sum + s.answerable, 0),
    seconds: sections.reduce((sum, s) => sum + s.seconds, 0),
  }
}

export function secondsForYear(config: PaperSpec, count: number) {
  return count ? Math.max(1, Math.floor((config.duration_s * count) / config.questions)) : 0
}

export function selectionLabel(selection: Selection | undefined) {
  return selection === 'multiple' ? 'Select all that apply' : selection === 'typed' ? 'Typed answer' : 'Single choice'
}

export function marksLabel(rule: Scoring) {
  if (rule.correct === 1 && !rule.wrong && !rule.partial) return '1 mark each, no negative marking'
  return `+${rule.correct} correct · ${rule.wrong < 0 ? '−' + Math.abs(rule.wrong) : '0'} wrong · 0 skipped` +
    (rule.partial ? ` · +${rule.partial} per correct choice for a partial answer with no mistakes` : '')
}

/** A full paper contributes only that section's marks to the section trend. */
export function sectionTests(attempts: Attempt[], subject: string) {
  return attempts.flatMap(a => {
    if (a.subject === subject) return [a]
    const section = a.subject === 'all' && a.section_scores?.[subject]
    return section ? [{ ...a, ...section }] : []
  })
}
