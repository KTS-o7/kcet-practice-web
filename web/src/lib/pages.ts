// React.lazy and early navigation hints share the browser's module cache.
export const pages = {
  setup: () => import('../routes/Setup'),
  test: () => import('../routes/Test'),
  results: () => import('../routes/Results'),
  progress: () => import('../routes/Progress'),
  history: () => import('../routes/History'),
  account: () => import('../routes/Account'),
  admin: () => import('../routes/Admin'),
  student: () => import('../routes/AdminStudent'),
}

export function warmPage(path: string) {
  if ((navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData) return
  const page = path.split('/')[1]
  const key = page === 'practice' ? 'setup' : path.startsWith('/admin/students/') ? 'student' : page
  if (Object.hasOwn(pages, key)) void pages[key as keyof typeof pages]().catch(() => {})
}

export function warmLink(event: { target: EventTarget | null }) {
  const link = event.target instanceof Element && event.target.closest('a')
  if (link && link.origin === location.origin) warmPage(link.pathname)
}

export function whenIdle(job: () => void) {
  if (typeof requestIdleCallback === 'function') {
    const id = requestIdleCallback(job, { timeout: 1200 })
    return () => cancelIdleCallback(id)
  }
  const id = window.setTimeout(job, 200)
  return () => window.clearTimeout(id)
}
