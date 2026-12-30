export type SectionColor = 'amber' | 'teal' | 'purple' | 'blue' | 'rose' | 'green'
export type Selection = 'single' | 'multiple' | 'typed'
export interface Scoring {
  correct: number
  wrong: number
  partial?: number
}
export interface PaperSpec {
  questions: number
  duration_s: number
}
export interface Subsection {
  id: string
  name: string
  questions: number
  answer_limit?: number
  selection?: Selection
  scoring?: Scoring
}
export interface SectionProfile {
  id: string
  name: string
  short_name: string
  color: SectionColor
  paper?: PaperSpec
  subsections?: Subsection[]
  selection?: Selection
  scoring?: Scoring
}
export interface ExamProfile {
  practice_note?: string
  resources?: { label: string; url: string }[]
  id: string
  name: string
  full_label: string
  sections: SectionProfile[]
  paper: PaperSpec
  scoring: Scoring
  selection?: Selection
  timing?: 'shared' | 'section'
  quick: { seconds_per_question: number; counts: number[]; default_count: number; max_count: number }
  past_paper_source_type: string
  chapter_groups: { key: string; label: string }[]
  features: { out_of_syllabus: boolean }
  labels: {
    section: string
    section_plural: string
    chapter: string
    chapter_plural: string
    answer_key_kind: string
    paper_note: string
  }
}
export interface ExamSummary { id: string; name: string; full_label: string }
export type SubjectId = string
export type AttemptSubject = string
export type Mode = 'mock' | 'full' | 'quick' | 'chapter' | 'year'

export interface User {
  id: number
  name: string
  admin?: boolean
  has_recovery?: boolean
  /** usage analytics while logged in: null = not asked yet */
  analytics?: boolean | null
  analytics_id?: string
}

/** Sign-up and password reset hand back a one-time recovery code to show the student. */
export interface WithRecovery extends User {
  recovery_code: string
}

export interface ChapterMeta {
  id: string
  name: string
  class: number
  in_syllabus: boolean
  count: number
  pyq: number
  out_of_syllabus: number
}

export interface SubjectMeta {
  id: SubjectId
  count: number
  pyq: number
  chapters: ChapterMeta[] | null
  subsections?: { id: string; count: number; out_of_syllabus: number }[]
  mixed_scoring?: boolean
}

export interface Paper {
  id: string
  subject: SubjectId
  year: number
  name: string
  count: number
}

export interface Meta {
  exam: ExamProfile
  subjects: SubjectMeta[]
  papers: Paper[]
  flagged: number
}

export interface Attempt {
  exam: string
  id: string
  subject: AttemptSubject
  mode: Mode
  practice: boolean
  title: string
  duration_s: number
  started_at: number
  submitted_at: number | null
  score: number | null
  max_score: number
  scoring: Scoring
  paper?: string
  chapters?: string[]
  include_oos?: boolean
  section_windows?: { subject: string; starts_at: number; ends_at: number }[]
  section_scores?: Record<string, { score: number; max_score: number; total: number }>
  total: number
  answered?: number
}

export interface Question {
  id: string
  subject: SubjectId
  chapter: string
  chapter_name: string
  stem: string
  options: string[]
  images: string[] | null
  source_label: string
  selection: Selection
  scoring: Scoring
  subsection?: string
  subsection_name?: string
  answer_limit?: number
}

export interface ResponseRow {
  qid: string
  choices: number[] | null
  /** The number typed for a typed question. */
  text?: string
  marked: boolean
  time_ms: number
  revealed: boolean
}

export interface ReviewItem {
  explanation?: string
  qid: string
  answer: number
  accepted: number[] | null
  /** Every accepted number of a typed question. */
  accepted_text?: string[]
  correct: boolean
  choices: number[] | null
  text?: string
  marks: number
}

export interface AttemptDetail {
  attempt: Attempt
  questions: Question[]
  responses: ResponseRow[]
  review: Record<string, ReviewItem>
  deadline: number
  now: number
}

export interface CreateAttemptInput {
  mode: Mode
  subject?: SubjectId
  count?: number
  chapters?: string[]
  paper?: string
  practice: boolean
  timed: boolean
  include_oos: boolean
}

export interface SubjectStat {
  answered: number
  correct: number
  skipped: number
  unique: number
  time_ms: number
}

export interface ChapterStat {
  subject: SubjectId
  chapter: string
  name: string
  answered: number
  correct: number
  skipped: number
  time_ms: number
}

export interface Stats {
  subjects: Record<SubjectId, SubjectStat>
  chapters: ChapterStat[]
  attempts: Attempt[]
  days: Record<string, number>
}

/* ---------- Owner dashboard (/api/admin/overview) ---------- */

export interface AdminTotals {
  signups: number
  active: number
  tests: number
  answered: number
}

export interface AdminDay extends AdminTotals {
  day: string // YYYY-MM-DD, IST
}

export interface AdminCohort {
  week: string
  size: number
  weeks: (number | null)[]
}

export interface AdminCount {
  key: string
  started: number
  finished: number
}

export interface AdminSubjectCount extends Omit<AdminCount, 'key'> {
  exam: string
  subject: AttemptSubject
}

export interface AdminChapter {
  exam: string
  subject: SubjectId
  chapter: string
  name: string
  answered: number
  correct: number
}

export interface AdminSuspect {
  exam: string
  id: string
  subject: SubjectId
  chapter_name: string
  source: string
  stem: string
  options: string[]
  accepted: number[]
  picks: number[]
  students: number
  top: number
  live: boolean
}

export interface AdminReport {
  exam: string
  id: number
  user: string
  qid: string
  subject?: SubjectId | ''
  chapter_name?: string
  note: string
  created_at: number
}

export interface AdminStudent {
  id: number
  name: string
  joined: number
  last_active: number
  tests: number
  answered: number
  score: number
  total: number
}

export interface AdminOverview {
  generated_at: number
  today: AdminTotals
  week: AdminTotals
  students_total: number
  days: AdminDay[]
  retention: AdminCohort[]
  modes: AdminCount[]
  exams: AdminCount[]
  subjects: AdminSubjectCount[]
  kinds: AdminCount[]
  hardest: AdminChapter[]
  suspects: AdminSuspect[]
  reports: AdminReport[]
  students: AdminStudent[]
  thresholds: { suspect_min_students: number; suspect_max_correct: number; suspect_min_top: number; hard_min_answers: number }
}

export interface AdminStudentDetail {
  student: { id: number; name: string; joined: number; last_active: number }
  stats: Stats
  tests: Attempt[] // every test started, newest first
}
