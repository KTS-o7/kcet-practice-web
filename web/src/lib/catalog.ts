import type { ExamSummary } from './types'

export function chooseExam(exams: ExamSummary[], explicit: string | null, saved: string | null) {
  if (explicit === null && exams.length === 1) return exams[0]
  return exams.find((exam) => exam.id === (explicit ?? saved))
}

export function scopedHref(path: string, id?: string) {
  if (!id) return path
  const [base, fragment] = path.split('#', 2)
  const [pathname, query] = base.split('?', 2)
  const params = new URLSearchParams(query)
  params.set('exam', id)
  return pathname + '?' + params + (fragment ? '#' + fragment : '')
}

const key = (user: number) => 'kaagada:exam:' + user

export function readPreference(user: number, storage?: Pick<Storage, 'getItem'>) {
  try {
    return (storage ?? localStorage).getItem(key(user))
  } catch {
    return null
  }
}

export function savePreference(user: number, id: string, storage?: Pick<Storage, 'setItem'>) {
  try {
    (storage ?? localStorage).setItem(key(user), id)
  } catch {
    // The address bar still carries the choice in private browsing.
  }
}

// Go supplies only public exam names and a cookie presence hint. Vite uses the API.
export type ShellData = { exams: ExamSummary[]; hasCookie: boolean }
export function readShell(): ShellData | null {
  const raw = document.getElementById('kaagada-catalog')?.textContent
  return raw ? JSON.parse(raw) : null
}
