import { CheckIcon, XIcon } from '@phosphor-icons/react'
import { TYPED_MAX, typing } from '../../lib/choices'
import type { ReviewItem } from '../../lib/types'

/** The answer box of a typed question. Once `rv` is known it shows the result instead of taking input. */
export function TypedAnswer({
  text,
  rv,
  locked,
  onType,
  onEnter,
}: {
  text: string
  rv?: ReviewItem
  locked?: boolean
  onType?: (text: string) => void
  onEnter?: () => void
}) {
  const tone = !rv || !text ? 'border-line-strong bg-surface' : rv.correct ? 'border-correct bg-correct-tint' : 'border-wrong bg-wrong-tint'
  return (
    <label className="block">
      <span className="label mb-2 block text-muted">Your answer</span>
      <span className="flex items-center gap-3">
        <input
          type="text"
          autoComplete="off"
          spellCheck={false}
          maxLength={TYPED_MAX}
          value={text}
          placeholder={rv ? 'Not answered' : 'Type a number'}
          readOnly={!!rv || locked || !onType}
          onChange={(e) => {
            const next = typing(e.target.value)
            if (next != null) onType?.(next)
          }}
          onKeyDown={(e) => {
            if (e.key !== 'Enter' || e.nativeEvent.isComposing || !onEnter) return
            e.preventDefault()
            onEnter()
          }}
          className={`h-14 w-full max-w-[280px] rounded-[10px] border px-4 font-mono text-option num ${tone}`}
        />
        {rv && text && (
          <span className={`flex shrink-0 items-center gap-1 text-label ${rv.correct ? 'text-correct' : 'text-wrong'}`}>
            {rv.correct ? <CheckIcon size={16} weight="bold" aria-hidden /> : <XIcon size={16} weight="bold" aria-hidden />}
            {rv.correct ? 'Correct' : 'Wrong'}
          </span>
        )}
      </span>
    </label>
  )
}
