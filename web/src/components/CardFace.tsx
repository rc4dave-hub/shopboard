import { MessageSquare, Paperclip } from 'lucide-react'
import type { CardSummary, User } from '../types.ts'
import { dueInfo, initials, labelClass } from '../lib/format.ts'
import { cx } from './ui.tsx'

export function CardFace({ card, users, overlay = false }: { card: CardSummary; users: User[]; overlay?: boolean }) {
  const due = dueInfo(card.dueAt)
  const people = card.memberIds
    .map((id) => users.find((user) => user.id === id))
    .filter((user): user is User => Boolean(user))
  return (
    <article className={cx('rounded-lg border border-line bg-surface px-2.5 py-2 shadow-sm', overlay && 'w-72 rotate-1 shadow-xl')}>
      {card.labels.length > 0 && (
        <div className="mb-1.5 flex flex-wrap gap-1">
          {card.labels.map((label) => (
            <span key={label.id} className={cx('rounded px-1.5 py-0.5 text-[11px] font-medium leading-4', labelClass[label.color] ?? labelClass.slate)}>
              {label.name || label.color}
            </span>
          ))}
        </div>
      )}
      <h3 className="text-sm font-medium leading-snug">{card.title}</h3>
      <div className="mt-2 flex flex-wrap items-center gap-1.5 text-[11px]">
        {due && <span className={cx('rounded px-1.5 py-0.5 font-medium', due.className)}>{due.label}</span>}
        {card.checkTotal > 0 && (
          <span className="rounded bg-surface-2 px-1.5 py-0.5 font-medium text-muted">
            {card.checkDone}/{card.checkTotal}
          </span>
        )}
        {card.commentCount > 0 && (
          <span className="inline-flex items-center gap-0.5 text-muted">
            <MessageSquare size={12} /> {card.commentCount}
          </span>
        )}
        {card.attachmentCount > 0 && (
          <span className="inline-flex items-center gap-0.5 text-muted">
            <Paperclip size={12} /> {card.attachmentCount}
          </span>
        )}
        {people.length > 0 && (
          <span className="ml-auto flex -space-x-1">
            {people.slice(0, 3).map((person) => (
              <span key={person.id} title={person.displayName} className="inline-flex h-5 w-5 items-center justify-center rounded-full bg-accent text-[10px] font-semibold text-accent-ink ring-2 ring-surface">
                {initials(person.displayName)}
              </span>
            ))}
          </span>
        )}
      </div>
      {card.checkTotal > 0 && (
        <div className="mt-2 h-1 overflow-hidden rounded-full bg-line">
          <div className="h-full rounded-full bg-accent" style={{ width: `${Math.round((card.checkDone / card.checkTotal) * 100)}%` }} />
        </div>
      )}
    </article>
  )
}
