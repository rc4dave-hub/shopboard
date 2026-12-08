import {
  DndContext,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from '@dnd-kit/core'
import { SortableContext, arrayMove, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { Archive, GripVertical, Plus } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api, errorMessage } from '../api.ts'
import { useAuth } from '../auth.tsx'
import { usePolling } from '../lib/poll.ts'
import { relativeTime } from '../lib/format.ts'
import { useToast } from '../toast.tsx'
import type { BoardSummary, HomePayload } from '../types.ts'
import { Button, TextInput, cx } from '../components/ui.tsx'

export function HomePage() {
  const toast = useToast()
  const navigate = useNavigate()
  const { user } = useAuth()
  const admin = Boolean(user?.isAdmin)
  const [boards, setBoards] = useState<BoardSummary[]>([])
  const [archived, setArchived] = useState<BoardSummary[]>([])
  const [revision, setRevision] = useState(0)
  const [loaded, setLoaded] = useState(false)
  const [error, setError] = useState('')
  const [title, setTitle] = useState('')
  const [template, setTemplate] = useState(true)
  const [busy, setBusy] = useState(false)
  const [showArchived, setShowArchived] = useState(false)

  async function load(rev = 0) {
    const data = await api<HomePayload>(rev ? `/api/sync?revision=${rev}` : '/api/boards')
    if (data.changed === false) return
    setBoards(data.boards ?? [])
    setArchived(data.archived ?? [])
    setRevision(data.revision)
  }

  useEffect(() => {
    void load().then(() => setLoaded(true)).catch((err: unknown) => setError(errorMessage(err)))
  }, [])

  usePolling(() => {
    void load(revision).catch(() => {})
  }, 4000)

  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )

  async function create(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    try {
      const data = await api<{ board: { id: string } }>('/api/boards', { json: { title, template } })
      navigate(`/b/${data.board.id}`)
    } catch (err) {
      toast.error(errorMessage(err))
      setBusy(false)
    }
  }

  async function onDragEnd(event: DragEndEvent) {
    const { active, over } = event
    if (!over || active.id === over.id) return
    const oldIndex = boards.findIndex((board) => board.id === active.id)
    const newIndex = boards.findIndex((board) => board.id === over.id)
    if (oldIndex < 0 || newIndex < 0) return
    const next = arrayMove(boards, oldIndex, newIndex)
    setBoards(next)
    try {
      await api('/api/boards/reorder', { method: 'PUT', json: { ids: next.map((board) => board.id) } })
    } catch (err) {
      toast.error(errorMessage(err))
      void load().catch(() => {})
    }
  }

  async function rename(board: BoardSummary, title: string) {
    try {
      await api(`/api/boards/${board.id}`, { method: 'PATCH', json: { title } })
      void load()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  async function archive(board: BoardSummary, archivedFlag: boolean) {
    try {
      await api(`/api/boards/${board.id}/${archivedFlag ? 'archive' : 'restore'}`, { method: 'POST', json: {} })
      void load()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto max-w-3xl px-4 py-6 sm:py-8">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div>
            <h1 className="text-2xl font-semibold">Boards</h1>
            <p className="mt-1 text-sm text-muted">One board per machine, customer, or the whole floor.</p>
          </div>
        </div>
        {admin && (
          <form onSubmit={(event) => void create(event)} className="mt-5 rounded-2xl border border-line bg-surface p-4 shadow-sm">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
              <TextInput value={title} onChange={(event) => setTitle(event.target.value)} placeholder="Board name, like Haas VF-2 or Prototype" required aria-label="Board name" />
              <Button type="submit" disabled={busy} className="shrink-0">
                <Plus size={16} /> New board
              </Button>
            </div>
            <label className="mt-3 flex items-start gap-2 text-sm">
              <input type="checkbox" className="mt-1" checked={template} onChange={(event) => setTemplate(event.target.checked)} />
              <span>
                Start with shop stages
                <span className="mt-0.5 block text-xs text-muted">Incoming, Programming, Setup, On machine, Inspection, Ready</span>
              </span>
            </label>
          </form>
        )}

        {error && <p className="mt-4 text-sm text-danger">{error}</p>}
        {!loaded && !error && <p className="mt-6 text-sm text-muted">Loading boards…</p>}
        {loaded && boards.length === 0 && (
          <p className="mt-6 text-sm text-muted">
            {admin ? 'No boards yet. Create one and the crew will see it on their next look at this page.' : 'No boards yet.'}
          </p>
        )}

        <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={(event) => void onDragEnd(event)}>
          <SortableContext items={boards.map((board) => board.id)} strategy={verticalListSortingStrategy}>
            <ul className="mt-4 space-y-2">
              {boards.map((board) => (
                <BoardRow key={board.id} board={board} onRename={(value) => void rename(board, value)} onArchive={() => void archive(board, true)} />
              ))}
            </ul>
          </SortableContext>
        </DndContext>

        {archived.length > 0 && (
          <div className="mt-8">
            <button type="button" className="text-sm font-medium text-muted hover:text-ink" onClick={() => setShowArchived((value) => !value)}>
              {showArchived ? 'Hide' : 'Show'} archived boards ({archived.length})
            </button>
            {showArchived && (
              <ul className="mt-3 space-y-2">
                {archived.map((board) => (
                  <li key={board.id} className="flex items-center justify-between gap-3 rounded-xl border border-dashed border-line bg-surface/70 px-4 py-3">
                    <div>
                      <p className="font-medium">{board.title}</p>
                      <p className="text-xs text-muted">Archived</p>
                    </div>
                    <Button size="sm" variant="soft" onClick={() => void archive(board, false)}>Restore</Button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </div>
    </div>
  )
}

function BoardRow({ board, onRename, onArchive }: { board: BoardSummary; onRename: (title: string) => void; onArchive: () => void }) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({ id: board.id, data: { type: 'board' } })
  const [title, setTitle] = useState(board.title)
  useEffect(() => setTitle(board.title), [board.title])
  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={cx('flex items-center gap-2 rounded-xl border border-line bg-surface px-2 py-2 shadow-sm', isDragging && 'opacity-70')}
    >
      <button type="button" className="rounded-md p-2 text-muted hover:bg-surface-2" aria-label={`Reorder ${board.title}`} {...attributes} {...listeners}>
        <GripVertical size={16} />
      </button>
      <div className="min-w-0 flex-1">
        <input
          value={title}
          aria-label={`Rename ${board.title}`}
          onChange={(event) => setTitle(event.target.value)}
          onBlur={() => {
            const next = title.trim()
            if (next && next !== board.title) onRename(next)
            else setTitle(board.title)
          }}
          onKeyDown={(event) => {
            if (event.key === 'Enter') event.currentTarget.blur()
          }}
          className="w-full bg-transparent font-medium outline-none"
        />
        <p className="text-xs text-muted">
          <Link to={`/b/${board.id}`} className="hover:text-accent">
            {board.listCount} lists · {board.cardCount} cards
          </Link>
          <span> · updated {relativeTime(board.updatedAt)}</span>
          {board.visibility === 'members' && <span> · only selected people</span>}
        </p>
      </div>
      <Link to={`/b/${board.id}`} className="rounded-lg px-3 py-2 text-sm font-medium text-accent hover:bg-surface-2">Open</Link>
      <button type="button" className="rounded-lg p-2 text-muted hover:bg-surface-2 hover:text-ink" aria-label={`Archive ${board.title}`} onClick={onArchive}>
        <Archive size={16} />
      </button>
    </li>
  )
}
