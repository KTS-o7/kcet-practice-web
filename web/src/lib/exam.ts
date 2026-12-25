import { createContext, useContext, useEffect } from 'react'
import { useExams } from './queries'
import type { Attempt, ExamProfile, Mode, SectionColor } from './types'

const colors: Record<SectionColor, [string, string]> = {
  amber: ['bg-amber', 'text-amber'],
  teal: ['bg-teal', 'text-teal'],
  purple: ['bg-purple', 'text-purple'],
  blue: ['bg-blue', 'text-blue'],
  rose: ['bg-rose', 'text-rose'],
  green: ['bg-green', 'text-green'],
}

export function examView(profile: ExamProfile) {
  const sections = new Map(profile.sections.map(s => [s.id, s]))
  const sectionIds = Array.from(sections.keys())
  const color = (id: string) => sections.get(id)?.color
  const classes = (id: string) => {
    if (id === 'all') return ['bg-accent', 'text-accent']
    const key = color(id)
    return key ? colors[key] : ['bg-muted', 'text-muted']
  }
  const modeName: Record<Mode, string> = {
    mock: 'Full mock',
    full: profile.full_label,
    quick: 'Quick set',
    chapter: profile.labels.chapter + '-wise',
    year: 'Year-wise',
  }
  const n = sections.size
  return {
    ...profile,
    sectionIds,
    paperCount: ['zero', 'one', 'two', 'three', 'four', 'five'][n] ?? String(n),
    isSection: (id?: string) => !!id && sections.has(id),
    sectionName: (id: string) => id === 'all' ? profile.full_label : sections.get(id)?.name ?? id,
    sectionShort: (id: string) => id === 'all' ? profile.name : sections.get(id)?.short_name ?? id,
    sectionBg: (id: string) => classes(id)[0],
    sectionText: (id: string) => classes(id)[1],
    sectionStroke: (id: string) => `var(--color-${color(id) ?? 'muted'})`,
    modeName,
    attemptMeta: (a: Attempt) => `${modeName[a.mode]} · ${a.practice ? 'Practice' : 'Exam'}`,
  }
}

export const ExamContext = createContext<ReturnType<typeof examView> | null>(null)

export function useExam() {
  const exam = useContext(ExamContext)
  if (!exam) throw new Error('Missing exam provider')
  return exam
}

export function useFirstExam() {
  const exams = useExams()
  const first = exams.data?.[0]
  useEffect(() => {
    if (first) document.title = `Kaagada · ${first.name} practice`
  }, [first])
  return { exams, first }
}
