export function initials(name: string) {
  const parts = name.trim().split(/\s+/).slice(0, 2)
  const letters = parts.map((part) => part[0]?.toUpperCase() ?? '').join('')
  return letters || '?'
}

export function relativeTime(iso: string) {
  const then = new Date(iso).getTime()
  if (Number.isNaN(then)) return ''
  const seconds = Math.round((Date.now() - then) / 1000)
  if (seconds < 45) return 'just now'
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `${minutes}m ago`
  const hours = Math.round(minutes / 60)
  if (hours < 36) return `${hours}h ago`
  const days = Math.round(hours / 24)
  if (days < 14) return `${days}d ago`
  return new Date(iso).toLocaleDateString(undefined, { month: 'short', day: 'numeric' })
}

export function formatBytes(n: number) {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`
  return `${(n / (1024 * 1024)).toFixed(1)} MB`
}

export function formatWhen(iso: string) {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  })
}

export function byPosition<T extends { position: number; id: string }>(a: T, b: T) {
  return a.position - b.position || a.id.localeCompare(b.id)
}

export const labelClass: Record<string, string> = {
  red: 'bg-red-600 text-white',
  orange: 'bg-orange-500 text-white',
  amber: 'bg-amber-400 text-stone-950',
  yellow: 'bg-yellow-300 text-stone-950',
  lime: 'bg-lime-500 text-stone-950',
  green: 'bg-green-700 text-white',
  teal: 'bg-teal-700 text-white',
  sky: 'bg-sky-500 text-white',
  blue: 'bg-blue-700 text-white',
  indigo: 'bg-indigo-600 text-white',
  purple: 'bg-purple-600 text-white',
  pink: 'bg-pink-500 text-white',
  slate: 'bg-slate-500 text-white',
}

export const labelColors = Object.keys(labelClass)

export function dueInfo(due: string, today = localToday()) {
  if (!due) return null
  const [year, month, day] = due.split('-').map(Number)
  const label = new Date(year, (month ?? 1) - 1, day ?? 1).toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
  })
  if (due < today) {
    return { label: `Overdue · ${label}`, className: 'bg-red-100 text-red-900 dark:bg-red-950 dark:text-red-200' }
  }
  if (due === today) {
    return { label: `Today · ${label}`, className: 'bg-amber-100 text-amber-950 dark:bg-amber-950 dark:text-amber-100' }
  }
  return { label, className: 'bg-surface-2 text-muted' }
}

export function localToday(date = new Date()) {
  const y = date.getFullYear()
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}

export function addDays(iso: string, days: number) {
  const [year, month, day] = iso.split('-').map(Number)
  const date = new Date(year, (month ?? 1) - 1, day ?? 1)
  date.setDate(date.getDate() + days)
  return localToday(date)
}
