import { useState } from 'react'
import papers from '../lib/catArchive.json'
import { Dialog } from './Dialog'

const years = [...new Set(papers.map(p => p.year))].reverse()
const sections = ['VARC', 'DILR', 'QA']

export default function CatArchive({ userId, close }: { userId: number; close: () => void }) {
  const [paper, select] = useState(() => papers.find(p => p.year === years[0] && p.section === 'VARC')!)
  const { year, slot, section } = paper
  const slots = [...new Set(papers.filter(p => p.year === year).map(p => p.slot))]
  function change(y: number, s: number, subject: string) {
    const available = papers.filter(p => p.year === y && p.slot === s)
    select(available.find(p => p.section === subject) ?? available[0])
  }
  const url = `https://online.2iim.com/CAT-question-paper/CAT-${year}-Question-Paper-Slot-${slot}-${section === 'QA' ? 'Quant' : section}/`
  const storage = `cat-sheet-v1:${userId}:${year}:${slot}:${section}`
  return (
    <Dialog open onClose={close} title="CAT past papers" labelledBy="archive-title" className="max-w-[96vw]!">
      <div className="mb-3 flex flex-wrap items-center gap-2 text-label">
        <select aria-label="Paper year" className="btn" value={year} onChange={e => change(Number(e.target.value), 1, section)}>
          {years.map(y => <option key={y}>{y}</option>)}
        </select>
        <select aria-label="Paper slot" className="btn" value={slot} onChange={e => change(year, Number(e.target.value), section)}>
          {slots.map(s => <option key={s} value={s}>Slot {s}</option>)}
        </select>
        {sections.map(name => (
          <button key={name} className={section === name ? 'btn btn-primary' : 'btn'}
            aria-pressed={section === name}
            disabled={!papers.some(p => p.year === year && p.slot === slot && p.section === name)}
            onClick={() => change(year, slot, name)}>{name}</button>
        ))}
        {year === 2026 && slot !== 1 && <span className="text-muted">VARC unavailable</span>}
        <a className="link ml-auto" href={url} target="_blank" rel="noopener noreferrer">Open on 2IIM ↗</a>
      </div>
      <div className="grid gap-4 md:grid-cols-[1fr_18rem]">
        <iframe key={url} title="2IIM question paper" className="h-[70dvh] w-full rounded-ctl border border-line bg-raised"
          src={url} sandbox="allow-scripts allow-same-origin" referrerPolicy="no-referrer" />
        <AnswerSheet key={storage} storage={storage} keys={paper.keys} />
      </div>
    </Dialog>
  )
}

function AnswerSheet({ storage, keys }: { storage: string; keys: string }) {
  const blank = '-'.repeat(keys.length)
  const [answers, setAnswers] = useState(() => {
    try {
      const saved = localStorage.getItem(storage)
      if (saved?.length === keys.length && /^[-ABCD]+$/.test(saved)) return saved
    } catch { /* Private browsing may disable storage. */ }
    return blank
  })
  const [saved, setSaved] = useState(true)
  const [review, setReview] = useState(false)
  const questions = Array.from(keys, (key, i) => ({ key, i })).filter(q => q.key !== '-')
  const answered = questions.filter(({ i }) => answers[i] !== '-').length
  const correct = questions.filter(({ key, i }) => answers[i] === key).length
  const wrong = answered - correct
  function update(value: string) {
    setAnswers(value)
    try {
      localStorage.setItem(storage, value)
      setSaved(true)
    } catch { setSaved(false) }
  }
  return (
    <section aria-label="MCQ answer sheet" className="flex h-[70dvh] flex-col gap-2 text-label">
      <h3 className="text-h2" aria-live="polite">
        {review ? `Score ${3 * correct - wrong} / ${3 * questions.length}` : `${answered} of ${questions.length} MCQs answered`}
      </h3>
      <p className="text-muted">{review
        ? `${correct} correct · ${wrong} wrong · ${questions.length - answered} skipped`
        : 'Use the paper’s question numbers. Typed answers are omitted. +3 correct, −1 wrong, 0 skipped.'}</p>
      <div className="min-h-0 flex-1 overflow-y-auto border-y border-line">
        {questions.map(({ key, i }) => (
          <div key={i} className="flex items-center gap-1 border-b border-line py-1.5">
            <span className="w-9 tabular-nums">Q{i + 1}</span>
            {Array.from('ABCD', letter => (
              <button key={letter} disabled={review} aria-label={`Question ${i + 1} option ${letter}`}
                aria-pressed={answers[i] === letter}
                className={`btn btn-sm w-9 ${answers[i] === letter ? 'btn-primary' : ''}`}
                onClick={() => update(answers.slice(0, i) + (answers[i] === letter ? '-' : letter) + answers.slice(i + 1))}>
                {letter}
              </button>
            ))}
            {review && <span className="font-semibold" aria-label={`Answer ${key}`}>✓ {key}</span>}
          </div>
        ))}
      </div>
      <p className="text-muted">{saved ? 'Practice only · Answers saved in this browser.' : 'Storage unavailable. Answers will be lost on exit.'}</p>
      <div className="flex gap-2">
        <button className="btn btn-primary flex-1" onClick={() => setReview(!review)}>{review ? 'Edit answers' : 'Check score'}</button>
        {review && <button className="btn" onClick={() => { update(blank); setReview(false) }}>Retry</button>}
      </div>
    </section>
  )
}
