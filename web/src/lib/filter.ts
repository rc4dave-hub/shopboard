import type { CardSummary } from '../types.ts'
import { addDays, localToday } from './format.ts'

export type DueFilter = '' | 'overdue' | 'today' | 'week' | 'none'

export type CardFilter = {
  text: string
  label: string
  member: string
  due: DueFilter
}

export const emptyFilter: CardFilter = { text: '', label: '', member: '', due: '' }

export function filterActive(filter: CardFilter) {
  return Boolean(filter.text.trim() || filter.label || filter.member || filter.due)
}

export function cardMatches(card: CardSummary, filter: CardFilter, today = localToday()) {
  const needle = filter.text.trim().toLowerCase()
  if (needle && !`${card.title}\n${card.description}`.toLowerCase().includes(needle)) return false
  if (filter.label && !card.labels.some((label) => label.id === filter.label)) return false
  if (filter.member && !card.memberIds.includes(filter.member)) return false
  if (filter.due === 'overdue') return card.dueAt !== '' && card.dueAt < today
  if (filter.due === 'today') return card.dueAt === today
  if (filter.due === 'week') {
    const end = addDays(today, 7)
    return card.dueAt !== '' && card.dueAt >= today && card.dueAt <= end
  }
  if (filter.due === 'none') return card.dueAt === ''
  return true
}
