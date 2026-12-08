import { Trash2, X } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { api, errorMessage } from '../api.ts'
import { Markdown } from '../lib/markdown.tsx'
import { formatBytes, formatWhen, labelClass, labelColors } from '../lib/format.ts'
import { useAuth } from '../auth.tsx'
import { useToast } from '../toast.tsx'
import type { BoardPayload, CardDetail } from '../types.ts'
import { Button, Select, TextArea, TextInput, cx } from './ui.tsx'

const imageTypes = new Set(['image/jpeg', 'image/png', 'image/gif', 'image/webp'])

export function CardModal({
  cardId,
  board,
  revision,
  onClose,
  onChanged,
  onArchive,
}: {
  cardId: string
  board: BoardPayload
  revision: number
  onClose: () => void
  onChanged: () => void
  onArchive: () => void
}) {
  const toast = useToast()
  const { user } = useAuth()
  const rootRef = useRef<HTMLDivElement>(null)
  const [detail, setDetail] = useState<CardDetail | null>(null)
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [editingNotes, setEditingNotes] = useState(false)
  const [error, setError] = useState('')

  async function load() {
    const data = await api<CardDetail>(`/api/cards/${cardId}`)
    setDetail(data)
    const root = rootRef.current
    const active = document.activeElement
    if (!root?.contains(active) || (active instanceof HTMLElement && active.dataset.keep !== 'title')) {
      setTitle(data.card.title)
    }
    if (!root?.contains(active) || (active instanceof HTMLElement && active.dataset.keep !== 'notes')) {
      setDescription(data.card.description)
      if (!data.card.description) setEditingNotes(true)
    }
    return data
  }

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  useEffect(() => {
    const root = rootRef.current
    if (root?.contains(document.activeElement)) return
    void load().catch((err: unknown) => setError(errorMessage(err)))
    // Reload when someone else changes the board, unless this dialog is being typed in.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cardId, revision])

  async function run(action: () => Promise<unknown>) {
    try {
      await action()
      onChanged()
      await load()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  if (error && !detail) {
    return (
      <Modal onClose={onClose}>
        <p className="text-sm">{error}</p>
      </Modal>
    )
  }
  if (!detail) {
    return (
      <Modal onClose={onClose}>
        <p className="text-sm text-muted">Loading card…</p>
      </Modal>
    )
  }

  const listName = board.lists.find((list) => list.id === detail.card.listId)?.title ?? 'List'
  const activeLists = board.lists.filter((list) => !list.archived)

  return (
    <Modal onClose={onClose} wide>
      <div ref={rootRef}>
        <div className="flex items-start justify-between gap-3">
          <p className="text-xs font-medium tracking-wide text-muted uppercase">{listName}</p>
          <span className="flex items-center gap-1">
            {user?.isAdmin && !detail.card.archived && (
              <button type="button" aria-label="Archive card" onClick={onArchive} className="rounded p-1 text-muted hover:bg-surface-2 hover:text-danger">
                <Trash2 size={18} />
              </button>
            )}
            <button type="button" aria-label="Close card" onClick={onClose} className="rounded p-1 hover:bg-surface-2"><X size={18} /></button>
          </span>
        </div>
        {detail.card.archived && (
          <p className="mt-2 rounded-lg bg-amber-100 px-3 py-2 text-sm text-amber-950 dark:bg-amber-950 dark:text-amber-100">
            This card is archived.
          </p>
        )}
        <input
          data-keep="title"
          value={title}
          aria-label="Card title"
          onChange={(event) => setTitle(event.target.value)}
          onBlur={() => {
            const next = title.trim()
            if (next && next !== detail.card.title) void run(() => api(`/api/cards/${cardId}`, { method: 'PATCH', json: { title: next } }))
          }}
          className="mt-1 w-full bg-transparent text-xl font-semibold outline-none"
        />

        <div className="mt-4 grid gap-6 lg:grid-cols-[minmax(0,1fr)_16rem]">
          <div className="space-y-6">
            <section>
              <div className="mb-1 flex items-center justify-between">
                <h3 className="text-sm font-semibold">Notes</h3>
                {detail.card.description && (
                  <button type="button" className="text-xs text-accent" onClick={() => setEditingNotes((value) => !value)}>
                    {editingNotes ? 'Preview' : 'Edit'}
                  </button>
                )}
              </div>
              {editingNotes ? (
                <TextArea
                  data-keep="notes"
                  value={description}
                  placeholder="Dimensions, setup notes, material. Markdown works."
                  onChange={(event) => setDescription(event.target.value)}
                  onBlur={() => {
                    if (description !== detail.card.description) {
                      void run(() => api(`/api/cards/${cardId}`, { method: 'PATCH', json: { description } }))
                    }
                  }}
                />
              ) : (
                <Markdown text={description} />
              )}
            </section>

            <section>
              <h3 className="text-sm font-semibold">Checklists</h3>
              <div className="mt-2 space-y-4">
                {detail.checklists.map((list) => {
                  const done = list.items.filter((item) => item.done).length
                  return (
                    <div key={list.id}>
                      <div className="flex items-center justify-between gap-2">
                        <p className="text-sm font-medium">{list.title}</p>
                        <button type="button" className="text-xs text-muted hover:text-danger" onClick={() => void run(() => api(`/api/checklists/${list.id}`, { method: 'DELETE' }))}>Remove</button>
                      </div>
                      <p className="text-xs text-muted">{done} of {list.items.length}</p>
                      <div className="mt-1 h-1 overflow-hidden rounded-full bg-line">
                        <div className="h-full bg-accent" style={{ width: list.items.length ? `${Math.round((done / list.items.length) * 100)}%` : '0%' }} />
                      </div>
                      <ul className="mt-2 space-y-1">
                        {list.items.map((item) => (
                          <li key={item.id} className="flex items-center gap-2 text-sm">
                            <input
                              type="checkbox"
                              checked={item.done}
                              aria-label={item.title}
                              onChange={(event) => void run(() => api(`/api/checklist-items/${item.id}`, { method: 'PATCH', json: { done: event.target.checked } }))}
                            />
                            <span className={cx(item.done && 'text-muted line-through')}>{item.title}</span>
                            <button type="button" className="ml-auto text-xs text-muted hover:text-danger" aria-label={`Remove ${item.title}`} onClick={() => void run(() => api(`/api/checklist-items/${item.id}`, { method: 'DELETE' }))}>×</button>
                          </li>
                        ))}
                      </ul>
                      <ItemForm onAdd={(itemTitle) => run(() => api(`/api/checklists/${list.id}/items`, { json: { title: itemTitle } }))} />
                    </div>
                  )
                })}
              </div>
              <AddRow placeholder="Checklist name" label="Add checklist" onAdd={(value) => run(() => api(`/api/cards/${cardId}/checklists`, { json: { title: value } }))} />
            </section>

            <section>
              <h3 className="text-sm font-semibold">Files</h3>
              <ul className="mt-2 space-y-2">
                {detail.attachments.map((file) => (
                  <li key={file.id} className="rounded-lg border border-line p-2">
                    {imageTypes.has(file.mime) && (
                      <a href={`/api/attachments/${file.id}`} target="_blank" rel="noreferrer">
                        <img src={`/api/attachments/${file.id}`} alt={file.filename} className="mb-2 max-h-48 rounded-md" />
                      </a>
                    )}
                    <div className="flex items-center gap-2 text-sm">
                      <a className="min-w-0 flex-1 truncate font-medium text-accent" href={`/api/attachments/${file.id}?download=1`}>{file.filename}</a>
                      <span className="text-xs text-muted">{formatBytes(file.size)}</span>
                      <button type="button" className="text-xs text-muted hover:text-danger" onClick={() => void run(() => api(`/api/attachments/${file.id}`, { method: 'DELETE' }))}>Remove</button>
                    </div>
                  </li>
                ))}
              </ul>
              <label className="mt-2 inline-flex cursor-pointer rounded-lg bg-surface-2 px-3 py-2 text-sm font-medium hover:bg-line/60">
                Attach a file
                <input
                  type="file"
                  className="sr-only"
                  onChange={(event) => {
                    const file = event.target.files?.[0]
                    event.target.value = ''
                    if (!file) return
                    const body = new FormData()
                    body.set('file', file)
                    void run(() => api(`/api/cards/${cardId}/attachments`, { body }))
                  }}
                />
              </label>
              <p className="mt-1 text-xs text-muted">Drawings, photos, and PDFs. 25 MB each.</p>
            </section>

            <section>
              <h3 className="text-sm font-semibold">Comments</h3>
              <ul className="mt-2 space-y-3">
                {detail.comments.map((comment) => (
                  <li key={comment.id}>
                    <p className="text-sm">
                      <span className="font-medium">{comment.user?.displayName ?? 'Former user'}</span>
                      <span className="ml-2 text-xs text-muted">{formatWhen(comment.createdAt)}</span>
                    </p>
                    <p className="text-sm whitespace-pre-wrap">{comment.body}</p>
                    {(comment.user?.id === user?.id || user?.isAdmin) && (
                      <button type="button" className="text-xs text-muted hover:text-danger" onClick={() => void run(() => api(`/api/comments/${comment.id}`, { method: 'DELETE' }))}>Delete</button>
                    )}
                  </li>
                ))}
              </ul>
              <CommentForm onAdd={(body) => run(() => api(`/api/cards/${cardId}/comments`, { json: { body } }))} />
            </section>
          </div>

          <aside className="space-y-4">
            <section>
              <h3 className="text-xs font-semibold tracking-wide text-muted uppercase">Due</h3>
              <input
                type="date"
                value={detail.card.dueAt || ''}
                className="mt-1 w-full rounded-lg border border-line bg-surface px-2 py-1.5 text-sm"
                onChange={(event) => void run(() => api(`/api/cards/${cardId}`, { method: 'PATCH', json: { dueAt: event.target.value } }))}
              />
              {detail.card.dueAt && (
                <button type="button" className="mt-1 text-xs text-muted hover:text-ink" onClick={() => void run(() => api(`/api/cards/${cardId}`, { method: 'PATCH', json: { dueAt: '' } }))}>Clear date</button>
              )}
            </section>
            <section>
              <h3 className="text-xs font-semibold tracking-wide text-muted uppercase">Move to</h3>
              <Select
                className="mt-1"
                value={detail.card.listId}
                aria-label="Move to list"
                onChange={(event) => void run(() => api(`/api/cards/${cardId}/move`, { json: { listId: event.target.value, index: 0 } }))}
              >
                {activeLists.map((list) => (
                  <option key={list.id} value={list.id}>{list.title}</option>
                ))}
              </Select>
            </section>
            <section>
              <h3 className="text-xs font-semibold tracking-wide text-muted uppercase">People</h3>
              <div className="mt-1 flex flex-wrap gap-1">
                {board.users.filter((person) => !person.disabled).map((person) => {
                  const on = detail.card.memberIds.includes(person.id)
                  return (
                    <button
                      key={person.id}
                      type="button"
                      onClick={() => void run(() => on
                        ? api(`/api/cards/${cardId}/members/${person.id}`, { method: 'DELETE' })
                        : api(`/api/cards/${cardId}/members`, { json: { userId: person.id } }))}
                      className={cx('rounded-full px-2 py-1 text-xs', on ? 'bg-accent text-accent-ink' : 'bg-surface-2 text-ink')}
                    >
                      {person.displayName}
                    </button>
                  )
                })}
              </div>
            </section>
            <section>
              <h3 className="text-xs font-semibold tracking-wide text-muted uppercase">Labels</h3>
              <div className="mt-1 flex flex-wrap gap-1">
                {board.labels.map((label) => {
                  const on = detail.card.labels.some((item) => item.id === label.id)
                  return (
                    <button
                      key={label.id}
                      type="button"
                      onClick={() => void run(() => on
                        ? api(`/api/cards/${cardId}/labels/${label.id}`, { method: 'DELETE' })
                        : api(`/api/cards/${cardId}/labels`, { json: { labelId: label.id } }))}
                      className={cx('rounded px-2 py-1 text-xs font-medium', labelClass[label.color] ?? labelClass.slate, !on && 'opacity-40')}
                    >
                      {label.name || label.color}
                    </button>
                  )
                })}
              </div>
              {user?.isAdmin && (
                <LabelManager
                  labels={board.labels}
                  cards={board.cards}
                  boardId={board.board.id}
                  onChanged={() => void run(async () => {})}
                />
              )}
            </section>
            {user?.isAdmin && detail.card.archived && (
              <section className="flex flex-wrap gap-2">
                <Button size="sm" variant="soft" onClick={() => void run(() => api(`/api/cards/${cardId}/restore`, { method: 'POST', json: {} }))}>Restore</Button>
                <Button size="sm" variant="danger" onClick={() => {
                  if (window.confirm('Delete this card and its files forever?')) {
                    void run(async () => {
                      await api(`/api/cards/${cardId}`, { method: 'DELETE' })
                      onClose()
                    })
                  }
                }}>Delete forever</Button>
              </section>
            )}
          </aside>
        </div>
      </div>
    </Modal>
  )
}

function Modal({ children, onClose, wide = false }: { children: ReactNode; onClose: () => void; wide?: boolean }) {
  return (
    <div className="fixed inset-0 z-40 overflow-y-auto bg-ink/45 sm:p-4" onMouseDown={onClose}>
      <div className={cx('max-h-dvh overflow-y-auto bg-surface p-4 shadow-xl sm:mx-auto sm:my-0 sm:max-h-[calc(100dvh-2rem)] sm:rounded-2xl sm:p-6', wide ? 'sm:max-w-4xl' : 'sm:max-w-lg')} onMouseDown={(event) => event.stopPropagation()}>
        {children}
      </div>
    </div>
  )
}

function AddRow({ placeholder, label, onAdd }: { placeholder: string; label: string; onAdd: (value: string) => Promise<void> }) {
  const [value, setValue] = useState('')
  async function submit(event: FormEvent) {
    event.preventDefault()
    const next = value.trim()
    if (!next) return
    setValue('')
    await onAdd(next)
  }
  return (
    <form onSubmit={(event) => void submit(event)} className="mt-2 flex gap-2">
      <TextInput value={value} onChange={(event) => setValue(event.target.value)} placeholder={placeholder} aria-label={placeholder} />
      <Button type="submit" size="sm" className="shrink-0">{label}</Button>
    </form>
  )
}

function ItemForm({ onAdd }: { onAdd: (title: string) => Promise<void> }) {
  return <AddRow placeholder="Add an item" label="Add" onAdd={onAdd} />
}

function CommentForm({ onAdd }: { onAdd: (body: string) => Promise<void> }) {
  const [body, setBody] = useState('')
  async function submit(event: FormEvent) {
    event.preventDefault()
    const next = body.trim()
    if (!next) return
    setBody('')
    await onAdd(next)
  }
  return (
    <form onSubmit={(event) => void submit(event)} className="mt-3 space-y-2">
      <TextArea value={body} onChange={(event) => setBody(event.target.value)} placeholder="Leave a note for the next shift" rows={3} />
      <Button type="submit" size="sm">Comment</Button>
    </form>
  )
}

function labelUsage(cards: BoardPayload['cards'], labelId: string) {
  return cards.filter((card) => card.labels.some((label) => label.id === labelId)).length
}

function deleteLabelCopy(name: string, count: number) {
  const title = name.trim() || 'this label'
  const use = count === 0 ? 'It is not on any cards.' : count === 1 ? 'It is on 1 card.' : `It is on ${count} cards.`
  return `Delete “${title}”? ${use} Deleting it removes the label from every card on this board.`
}

function LabelManager({
  labels,
  cards,
  boardId,
  onChanged,
}: {
  labels: BoardPayload['labels']
  cards: BoardPayload['cards']
  boardId: string
  onChanged: () => void
}) {
  const toast = useToast()
  const { user } = useAuth()
  const canManage = Boolean(user?.isAdmin)
  const [name, setName] = useState('')
  const [color, setColor] = useState('teal')
  const [adding, setAdding] = useState(false)

  return (
    <div className="mt-3 space-y-2">
      <p className="text-xs font-medium text-muted">Board labels</p>
      <ul className="space-y-2">
        {labels.map((label) => (
          <LabelRow
            key={label.id}
            label={label}
            count={labelUsage(cards, label.id)}
            onSave={(nextName, nextColor) =>
              api(`/api/labels/${label.id}`, { method: 'PATCH', json: { name: nextName, color: nextColor } }).then(onChanged)
            }
            canDelete={canManage}
            onDelete={() => api(`/api/labels/${label.id}`, { method: 'DELETE' }).then(onChanged)}
            onError={(err) => toast.error(errorMessage(err))}
          />
        ))}
      </ul>
      {adding ? (
        <form
          className="space-y-2 rounded-lg border border-line p-2"
          onSubmit={(event) => {
            event.preventDefault()
            void api(`/api/boards/${boardId}/labels`, { json: { name, color } })
              .then(() => {
                setName('')
                setAdding(false)
                onChanged()
              })
              .catch((err: unknown) => toast.error(errorMessage(err)))
          }}
        >
          <TextInput value={name} onChange={(event) => setName(event.target.value)} placeholder="Label name" aria-label="New label name" />
          <ColorDots color={color} onPick={setColor} />
          <div className="flex gap-2">
            <Button type="submit" size="sm">Add label</Button>
            <Button size="sm" variant="ghost" onClick={() => setAdding(false)}>Cancel</Button>
          </div>
        </form>
      ) : canManage ? (
        <button type="button" className="text-xs text-accent" onClick={() => setAdding(true)}>New label</button>
      ) : null}
    </div>
  )
}

function LabelRow({
  label,
  count,
  canDelete,
  onSave,
  onDelete,
  onError,
}: {
  label: BoardPayload['labels'][number]
  count: number
  canDelete: boolean
  onSave: (name: string, color: string) => Promise<unknown>
  onDelete: () => Promise<unknown>
  onError: (err: unknown) => void
}) {
  const [name, setName] = useState(label.name)
  const [confirming, setConfirming] = useState(false)
  useEffect(() => setName(label.name), [label.name])

  function save(nextName: string, nextColor: string) {
    if (nextName === label.name && nextColor === label.color) return
    void onSave(nextName, nextColor).catch(onError)
  }

  return (
    <li className="rounded-lg border border-line p-2">
      <div className="flex items-center gap-2">
        <span className={cx('h-3 w-3 shrink-0 rounded-full', labelClass[label.color] ?? labelClass.slate)} aria-hidden="true" />
        <input
          value={name}
          aria-label={`Rename ${label.name || label.color}`}
          onChange={(event) => setName(event.target.value)}
          onBlur={() => save(name.trim(), label.color)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') event.currentTarget.blur()
          }}
          className="min-w-0 flex-1 bg-transparent text-sm outline-none"
        />
        {canDelete && (
          <button type="button" className="text-xs text-danger" onClick={() => setConfirming(true)}>
            Delete
          </button>
        )}
      </div>
      <div className="mt-2">
        <ColorDots color={label.color} onPick={(next) => save(name.trim(), next)} />
      </div>
      {confirming && (
        <div className="mt-2 rounded-md bg-surface-2 p-2">
          <p className="text-xs leading-relaxed">{deleteLabelCopy(label.name, count)}</p>
          <div className="mt-2 flex gap-2">
            <Button
              size="sm"
              variant="danger"
              onClick={() => {
                void onDelete().then(() => setConfirming(false)).catch(onError)
              }}
            >
              Delete label
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setConfirming(false)}>Cancel</Button>
          </div>
        </div>
      )}
    </li>
  )
}

function ColorDots({ color, onPick }: { color: string; onPick: (color: string) => void }) {
  return (
    <div className="flex flex-wrap gap-1">
      {labelColors.map((swatch) => (
        <button
          key={swatch}
          type="button"
          aria-label={swatch}
          onClick={() => onPick(swatch)}
          className={cx('h-5 w-5 rounded-full ring-offset-2 ring-offset-surface', labelClass[swatch], color === swatch && 'ring-2 ring-ink')}
        />
      ))}
    </div>
  )
}
