import { lazy, useEffect } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ErrorState, Skeleton } from './components/ui'
import { ExamProvider } from './lib/ExamProvider'
import { pages, warmPage } from './lib/pages'
import { attemptQuery } from './lib/queries'
import Exams from './routes/Exams'
import { createBrowserRouter, Link, Navigate, useLocation, useParams, useRouteError } from 'react-router'
import { AppShell, RequireAuth } from './components/Shell'
import Home from './routes/Home'
import Login from './routes/Login'

const Setup = lazy(pages.setup)
const Test = lazy(pages.test)
const Results = lazy(pages.results)
const Progress = lazy(pages.progress)
const History = lazy(pages.history)
const Admin = lazy(pages.admin)
const AdminStudent = lazy(pages.student)
const Account = lazy(pages.account)

function AttemptPage({ results = false }: { results?: boolean }) {
  const { id = '' } = useParams()
  const { pathname } = useLocation()
  const detail = useQuery({ ...attemptQuery(id), gcTime: 0 })
  useEffect(() => { warmPage(pathname) }, [pathname])
  if (detail.isPending) return <div className="p-4" aria-busy="true"><Skeleton className="h-12 w-full" /></div>
  if (detail.error) return (
    <main className="mx-auto max-w-lg px-4 py-24">
      <ErrorState error={detail.error} title="Couldn’t open this test." onRetry={() => detail.refetch()} />
      <Link to="/history" className="btn btn-secondary mt-4">All tests</Link>
    </main>
  )
  const a = detail.data.attempt
  const submitted = a.submitted_at != null
  if (submitted !== results) return <Navigate to={`/${submitted ? 'results' : 'test'}/${a.id}`} replace />
  return (
    <ExamProvider id={a.exam}>
      {results ? (
        <AppShell><Results key={id} d={detail.data} /></AppShell>
      ) : (
        <Test key={id} detail={detail.data} fetchedAt={detail.dataUpdatedAt} />
      )}
    </ExamProvider>
  )
}

function RouteError() {
  const err = useRouteError()
  const msg = err instanceof Error ? err.message : 'Something went wrong.'
  const chunk = /dynamically imported module|Importing a module script failed|Failed to fetch/i.test(msg)
  return (
    <div className="mx-auto max-w-md px-6 py-24 text-center">
      <p className="font-display text-h2">{chunk ? 'Kaagada was updated.' : 'This page hit a problem.'}</p>
      <p className="mt-2 text-muted">{chunk ? 'Reload to get the new version.' : msg}</p>
      <div className="mt-6 flex justify-center gap-2">
        <button type="button" className="btn btn-primary" onClick={() => window.location.reload()}>
          Reload
        </button>
        <Link to="/" className="btn btn-secondary">
          Home
        </Link>
      </div>
    </div>
  )
}

function NotFound() {
  return (
    <div className="mx-auto max-w-md py-20 text-center">
      <p className="font-display text-h1">Nothing on this page.</p>
      <p className="mt-2 text-muted">The link may be old.</p>
      <Link to="/" className="btn btn-secondary mt-6">
        Go home
      </Link>
    </div>
  )
}

export const router = createBrowserRouter([
  { path: '/login', element: <Login />, errorElement: <RouteError /> },
  {
    element: <RequireAuth />,
    errorElement: <RouteError />,
    children: [
      { path: '/test/:id', element: <AttemptPage /> },
      { path: '/results/:id', element: <AttemptPage results /> },
      { path: '/exams', element: <Exams /> },
      {
        element: <Exams />,
        children: [
          {
            element: <AppShell />,
            children: [
              { index: true, element: <Home /> },
              { path: '/practice/:subject', element: <Setup /> },
              { path: '/progress', element: <Progress /> },
              { path: '/history', element: <History /> },
              { path: '/account', element: <Account /> },
              { path: '/admin', element: <Admin /> },
              { path: '/admin/students/:id', element: <AdminStudent /> },
              { path: '*', element: <NotFound /> },
            ],
          },
        ],
      },
    ],
  },
])
