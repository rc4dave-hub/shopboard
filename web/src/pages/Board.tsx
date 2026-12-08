import {
  DndContext,
  DragOverlay,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  closestCenter,
  pointerWithin,
  useDroppable,
  useSensor,
  useSensors,
  type CollisionDetection,
  type DragEndEvent,
  type DragStartEvent,
} from '@dnd-kit/core'
import {
  SortableContext,
  arrayMove,
  horizontalListSortingStrategy,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { Archive, GripVertical, Plus, Share2, Trash2, X } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api, errorMessage } from '../api.ts'
import { useAuth } from '../auth.tsx'
import { CardFace } from '../components/CardFace.tsx'
import { CardModal } from '../components/CardModal.tsx'
import { Button, Select, TextInput, cx } from '../components/ui.tsx'
import { cardMatches, emptyFilter, filterActive, type CardFilter } from '../lib/filter.ts'
import { byPosition } from '../lib/format.ts'
import { usePolling } from '../lib/poll.ts'
import { useToast } from '../toast.tsx'
import type { BoardList, BoardPayload, CardSummary, User } from '../types.ts'

const collisionDetection: CollisionDetection = (args) => {
  const type = args.active.data.current?.type
  if (type === 'list') {
    return closestCenter({
      ...args,
      droppableContainers: args.droppableContainers.filter((container) => container.data.current?.type === 'list'),
    })
  }
  const cards = args.droppableContainers.filter((container) => container.data.current?.type === 'card')
  const overCards = pointerWithin({ ...args, droppableContainers: cards })
  if (overCards.length > 0) return overCards
  const drops = args.droppableContainers.filter((container) => container.data.current?.type === 'list-drop')
  const overDrops = pointerWithin({ ...args, droppableContainers: drops })
  if (overDrops.length > 0) return overDrops
  return closestCenter({ ...args, droppableContainers: [...cards, ...drops] })
}

function applyMove(cards: CardSummary[], cardId: string, toListId: string, index: number) {
  const active = cards.find((card) => card.id === cardId)
  if (!active || active.archived) return cards
  const from = active.listId
  const dest = cards.filter((card) => card.listId === toListId && !card.archived && card.id !== cardId).sort(byPosition)
  const at = Math.max(0, Math.min(index, dest.length))
  const nextDest = [...dest.slice(0, at), { ...active, listId: toListId }, ...dest.slice(at)]
  const positions = new Map(nextDest.map((card, position) => [card.id, position]))
  if (from !== toListId) {
    cards
      .filter((card) => card.listId === from && !card.archived && card.id !== cardId)
      .sort(byPosition)
      .forEach((card, position) => positions.set(card.id, position))
  }
  return cards.map((card) => {
    const position = positions.get(card.id)
    if (position === undefined) return card
    if (card.id === cardId) return { ...card, listId: toListId, position }
    if (card.listId === from || card.listId === toListId) return { ...card, position }
    return card
  })
}

export function BoardPage() {
  const { boardId = '' } = useParams()
  const toast = useToast()
  const { user } = useAuth()
  const admin = Boolean(user?.isAdmin)
  const [board, setBoard] = useState<BoardPayload | null>(null)
  const [error, setError] = useState('')
  const [filter, setFilter] = useState<CardFilter>(emptyFilter)
  const [openCard, setOpenCard] = useState<string | null>(null)
  const [activeId, setActiveId] = useState<string | null>(null)
  const [shareOpen, setShareOpen] = useState(false)
  const [archiveOpen, setArchiveOpen] = useState(false)
  const revision = useRef(0)
  const dragging = useRef(false)
  const suppressClick = useRef(false)
  const boardRef = useRef<BoardPayload | null>(null)
  boardRef.current = board

  async function reload() {
    const data = await api<BoardPayload>(`/api/boards/${boardId}`)
    revision.current = data.revision
    boardRef.current = data
    setBoard(data)
    return data
  }

  useEffect(() => {
    setBoard(null)
    setError('')
    setOpenCard(null)
    void reload().catch((err: unknown) => setError(errorMessage(err)))
    // boardId is the only trigger; reload closes over it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [boardId])

  usePolling(() => {
    if (dragging.current || !revision.current) return
    void api<BoardPayload>(`/api/boards/${boardId}/sync?revision=${revision.current}`)
      .then((data) => {
        if (!data.changed || dragging.current) return
        revision.current = data.revision
        setBoard(data)
      })
      .catch(() => {})
  }, 2500)

  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 6 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 180, tolerance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )

  if (error) {
    return (
      <div className="grid h-full place-items-center px-6 text-center">
        <div>
          <p className="text-lg font-medium">{error}</p>
          <Link to="/" className="mt-3 inline-block text-sm text-accent">Back to boards</Link>
        </div>
      </div>
    )
  }
  if (!board) return <div className="grid h-full place-items-center text-sm text-muted">Loading the board…</div>

  const lists = board.lists.filter((list) => !list.archived).sort(byPosition)
  const filtering = filterActive(filter)
  const activeCard = board.cards.find((card) => card.id === activeId) ?? null
  const activeList = board.lists.find((list) => list.id === activeId) ?? null

  function cardsFor(listId: string) {
    return board!.cards
      .filter((card) => card.listId === listId && !card.archived && (!filtering || cardMatches(card, filter)))
      .sort(byPosition)
  }

  function onDragStart(event: DragStartEvent) {
    dragging.current = true
    setActiveId(String(event.active.id))
  }

  async function onDragEnd(event: DragEndEvent) {
    const { active, over } = event
    suppressClick.current = true
    window.setTimeout(() => {
      suppressClick.current = false
    }, 80)
    setActiveId(null)
    const snapshot = boardRef.current
    try {
      if (active.data.current?.type === 'list' && over && active.id !== over.id && snapshot) {
        const ordered = snapshot.lists.filter((list) => !list.archived).sort(byPosition)
        const oldIndex = ordered.findIndex((list) => list.id === active.id)
        const newIndex = ordered.findIndex((list) => list.id === over.id)
        if (oldIndex >= 0 && newIndex >= 0) {
          const next = arrayMove(ordered, oldIndex, newIndex)
          const positions = new Map(next.map((list, index) => [list.id, index]))
          const optimistic = {
            ...snapshot,
            lists: snapshot.lists.map((list) =>
              positions.has(list.id) ? { ...list, position: positions.get(list.id) ?? list.position } : list,
            ),
          }
          boardRef.current = optimistic
          setBoard(optimistic)
          await api(`/api/boards/${boardId}/lists/reorder`, { method: 'PUT', json: { ids: next.map((list) => list.id) } })
        }
      } else if (active.data.current?.type === 'card' && over && !filtering && snapshot) {
        const card = snapshot.cards.find((item) => item.id === String(active.id))
        const overType = over.data.current?.type as string | undefined
        const toListId = (over.data.current?.listId as string | undefined) ?? null
        if (card && toListId && (overType === 'card' || overType === 'list-drop') && String(over.id) !== card.id) {
          const others = snapshot.cards
            .filter((item) => item.listId === toListId && !item.archived && item.id !== card.id)
            .sort(byPosition)
          const overIndex = overType === 'card' ? others.findIndex((item) => item.id === String(over.id)) : others.length
          const index = overIndex < 0 ? others.length : overIndex
          const cards = applyMove(snapshot.cards, card.id, toListId, index)
          const optimistic = { ...snapshot, cards }
          boardRef.current = optimistic
          setBoard(optimistic)
          await api(`/api/cards/${card.id}/move`, { json: { listId: toListId, index } })
        }
      }
      await reload()
    } catch (err) {
      toast.error(errorMessage(err))
      await reload().catch(() => {})
    } finally {
      dragging.current = false
    }
  }

  async function saveTitle(title: string) {
    try {
      await api(`/api/boards/${boardId}`, { method: 'PATCH', json: { title } })
      await reload()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  async function addList(title: string) {
    await api(`/api/boards/${boardId}/lists`, { json: { title } })
    await reload()
  }

  async function archiveCard(cardId: string) {
    try {
      await api(`/api/cards/${cardId}/archive`, { method: 'POST', json: {} })
      if (openCard === cardId) setOpenCard(null)
      await reload()
      toast.push('Card archived —', 'ok', {
        label: 'Undo',
        onClick: () => {
          void api(`/api/cards/${cardId}/restore`, { method: 'POST', json: {} })
            .then(() => reload())
            .catch((err: unknown) => toast.error(errorMessage(err)))
        },
      })
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  return (
    <div className="flex h-full flex-col">
      <div className="flex shrink-0 flex-col gap-2 border-b border-line bg-surface/70 px-3 py-2 sm:flex-row sm:items-center">
        <TitleField value={board.board.title} onSave={(value) => void saveTitle(value)} />
        <div className="flex flex-wrap items-center gap-2 sm:ml-auto">
          <Button size="sm" variant="soft" onClick={() => setShareOpen(true)}><Share2 size={14} /> Sharing</Button>
          <Button size="sm" variant="soft" onClick={() => setArchiveOpen(true)}><Archive size={14} /> Archived</Button>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              if (window.confirm('Archive this board? You can restore it from the home page.')) {
                void api(`/api/boards/${boardId}/archive`, { method: 'POST', json: {} }).then(() => reload())
              }
            }}
          >
            Archive board
          </Button>
        </div>
      </div>
      <FilterBar filter={filter} setFilter={setFilter} labels={board.labels} users={board.users} />
      {filtering && <p className="px-3 pt-2 text-xs text-muted">Filters are on, so cards stay put. Clear them to drag.</p>}

      <DndContext sensors={sensors} collisionDetection={collisionDetection} onDragStart={onDragStart} onDragEnd={(event) => void onDragEnd(event)} onDragCancel={() => { dragging.current = false; setActiveId(null); void reload() }}>
        <div className="board-scroll min-h-0 flex-1 overflow-x-auto overflow-y-hidden">
          <div className="flex h-full items-stretch gap-3 px-3 py-3">
            <SortableContext items={lists.map((list) => list.id)} strategy={horizontalListSortingStrategy}>
              {lists.map((list) => (
                <Column
                  key={list.id}
                  list={list}
                  cards={cardsFor(list.id)}
                  users={board.users}
                  dragDisabled={filtering}
                  onOpen={(id) => {
                    if (!suppressClick.current) setOpenCard(id)
                  }}
                  onRename={async (title) => {
                    await api(`/api/lists/${list.id}`, { method: 'PATCH', json: { title } })
                    await reload()
                  }}
                  onArchive={async () => {
                    await api(`/api/lists/${list.id}/archive`, { method: 'POST', json: {} })
                    await reload()
                  }}
                  onAdd={async (title) => {
                    await api(`/api/lists/${list.id}/cards`, { json: { title } })
                    await reload()
                  }}
                  canArchive={admin}
                  onArchiveCard={(cardId) => void archiveCard(cardId)}
                />
              ))}
            </SortableContext>
            {admin && <AddList onAdd={addList} />}
          </div>
        </div>
        <DragOverlay>
          {activeCard && <CardFace card={activeCard} users={board.users} overlay />}
          {activeList && <div className="rounded-xl bg-column px-4 py-3 text-sm font-semibold shadow-xl">{activeList.title}</div>}
        </DragOverlay>
      </DndContext>

      {openCard && (
        <CardModal
          cardId={openCard}
          board={board}
          revision={board.revision}
          onClose={() => setOpenCard(null)}
          onChanged={() => void reload()}
          onArchive={() => void archiveCard(openCard)}
        />
      )}
      {shareOpen && <ShareDialog board={board} onClose={() => setShareOpen(false)} onChanged={() => void reload()} />}
      {archiveOpen && (
        <ArchiveDrawer
          board={board}
          onClose={() => setArchiveOpen(false)}
          onChanged={() => void reload()}
          onOpen={(id) => {
            setArchiveOpen(false)
            setOpenCard(id)
          }}
        />
      )}
    </div>
  )
}

function TitleField({ value, onSave }: { value: string; onSave: (title: string) => void }) {
  const [title, setTitle] = useState(value)
  const focused = useRef(false)
  useEffect(() => {
    if (!focused.current) setTitle(value)
  }, [value])
  return (
    <input
      value={title}
      aria-label="Board name"
      onFocus={() => {
        focused.current = true
      }}
      onChange={(event) => setTitle(event.target.value)}
      onBlur={() => {
        focused.current = false
        const next = title.trim()
        if (next && next !== value) onSave(next)
        else setTitle(value)
      }}
      onKeyDown={(event) => {
        if (event.key === 'Enter') event.currentTarget.blur()
      }}
      className="w-full min-w-0 bg-transparent text-lg font-semibold outline-none sm:max-w-md"
    />
  )
}

function FilterBar({
  filter,
  setFilter,
  labels,
  users,
}: {
  filter: CardFilter
  setFilter: (filter: CardFilter) => void
  labels: BoardPayload['labels']
  users: User[]
}) {
  return (
    <div className="flex shrink-0 flex-wrap items-center gap-2 px-3 pt-2">
      <TextInput
        value={filter.text}
        onChange={(event) => setFilter({ ...filter, text: event.target.value })}
        placeholder="Search titles and notes"
        aria-label="Search cards"
        className="w-full sm:w-56!"
      />
      <Select aria-label="Filter by label" value={filter.label} onChange={(event) => setFilter({ ...filter, label: event.target.value })} className="w-full sm:w-40!">
        <option value="">Any label</option>
        {labels.map((label) => (
          <option key={label.id} value={label.id}>{label.name || label.color}</option>
        ))}
      </Select>
      <Select aria-label="Filter by person" value={filter.member} onChange={(event) => setFilter({ ...filter, member: event.target.value })} className="w-full sm:w-40!">
        <option value="">Anyone</option>
        {users.filter((user) => !user.disabled).map((user) => (
          <option key={user.id} value={user.id}>{user.displayName}</option>
        ))}
      </Select>
      <Select aria-label="Filter by due date" value={filter.due} onChange={(event) => setFilter({ ...filter, due: event.target.value as CardFilter['due'] })} className="w-full sm:w-40!">
        <option value="">Any due date</option>
        <option value="overdue">Overdue</option>
        <option value="today">Due today</option>
        <option value="week">Next 7 days</option>
        <option value="none">No date</option>
      </Select>
      {filterActive(filter) && (
        <Button size="sm" variant="ghost" onClick={() => setFilter(emptyFilter)}>Clear</Button>
      )}
    </div>
  )
}

function Column({
  list,
  cards,
  users,
  dragDisabled,
  onOpen,
  onRename,
  onArchive,
  canArchive,
  onArchiveCard,
  onAdd,
}: {
  list: BoardList
  cards: CardSummary[]
  users: User[]
  dragDisabled: boolean
  onOpen: (id: string) => void
  onRename: (title: string) => Promise<void>
  onArchive: () => Promise<void>
  canArchive: boolean
  onArchiveCard: (cardId: string) => void
  onAdd: (title: string) => Promise<void>
}) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: list.id,
    data: { type: 'list' },
  })
  const { setNodeRef: setDropRef } = useDroppable({ id: `drop:${list.id}`, data: { type: 'list-drop', listId: list.id } })
  const [title, setTitle] = useState(list.title)
  const [adding, setAdding] = useState(false)
  const [draft, setDraft] = useState('')
  const focused = useRef(false)
  useEffect(() => {
    if (!focused.current) setTitle(list.title)
  }, [list.title])

  async function submit(event: FormEvent) {
    event.preventDefault()
    const next = draft.trim()
    if (!next) return
    setDraft('')
    await onAdd(next)
  }

  return (
    <section
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={cx('flex h-full w-[min(19rem,84vw)] shrink-0 flex-col rounded-xl bg-column shadow-sm', isDragging && 'opacity-60')}
    >
      <header className="flex items-center gap-1 px-2 pt-2">
        <button type="button" className="rounded p-1 text-muted hover:bg-surface" aria-label={`Reorder list ${list.title}`} {...attributes} {...listeners}>
          <GripVertical size={16} />
        </button>
        <input
          value={title}
          aria-label="List name"
          onFocus={() => {
            focused.current = true
          }}
          onChange={(event) => setTitle(event.target.value)}
          onBlur={() => {
            focused.current = false
            const next = title.trim()
            if (next && next !== list.title) void onRename(next)
            else setTitle(list.title)
          }}
          onKeyDown={(event) => {
            if (event.key === 'Enter') event.currentTarget.blur()
          }}
          className="min-w-0 flex-1 bg-transparent text-sm font-semibold outline-none"
        />
        <span className="rounded-full bg-surface px-1.5 text-xs text-muted">{cards.length}</span>
        {canArchive && (
          <button
            type="button"
            className="rounded p-1 text-muted hover:bg-surface"
            aria-label={`Archive list ${list.title}`}
            onClick={() => {
              if (window.confirm(`Archive “${list.title}”? Cards in it stay with the list.`)) void onArchive()
            }}
          >
            <Archive size={14} />
          </button>
        )}
      </header>
      <div ref={setDropRef} className="min-h-16 flex-1 space-y-2 overflow-y-auto px-2 py-2">
        <SortableContext items={cards.map((card) => card.id)} strategy={verticalListSortingStrategy}>
          {cards.map((card) => (
            <SortableCard key={card.id} card={card} users={users} disabled={dragDisabled} onOpen={onOpen} onArchive={canArchive ? () => onArchiveCard(card.id) : undefined} />
          ))}
        </SortableContext>
      </div>
      <div className="px-2 pb-2">
        {adding ? (
          <form onSubmit={(event) => void submit(event)}>
            <TextInput
              autoFocus
              value={draft}
              onChange={(event) => setDraft(event.target.value)}
              placeholder="Card title"
              aria-label="New card title"
              onKeyDown={(event) => {
                if (event.key === 'Escape') setAdding(false)
              }}
            />
            <div className="mt-2 flex gap-2">
              <Button type="submit" size="sm">Add card</Button>
              <Button size="sm" variant="ghost" onClick={() => setAdding(false)}>Cancel</Button>
            </div>
          </form>
        ) : (
          <button type="button" className="flex w-full items-center gap-1 rounded-lg px-2 py-1.5 text-sm text-muted hover:bg-surface hover:text-ink" onClick={() => setAdding(true)}>
            <Plus size={15} /> Add a card
          </button>
        )}
      </div>
    </section>
  )
}

function SortableCard({ card, users, disabled, onOpen, onArchive }: { card: CardSummary; users: User[]; disabled: boolean; onOpen: (id: string) => void; onArchive?: () => void }) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: card.id,
    data: { type: 'card', listId: card.listId },
    disabled,
  })
  return (
    <div
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={cx('group relative', isDragging && 'opacity-40', disabled ? 'cursor-pointer' : 'cursor-grab active:cursor-grabbing')}
      {...attributes}
      {...listeners}
      onClick={() => onOpen(card.id)}
    >
      <CardFace card={card} users={users} />
      {onArchive && (
        <button
          type="button"
          className="card-archive absolute top-1.5 right-1.5 z-10 grid h-7 w-7 place-items-center rounded-md bg-surface text-muted shadow-sm ring-1 ring-line hover:text-danger"
          aria-label={`Archive ${card.title}`}
          onPointerDown={(event) => event.stopPropagation()}
          onMouseDown={(event) => event.stopPropagation()}
          onTouchStart={(event) => event.stopPropagation()}
          onClick={(event) => {
            event.stopPropagation()
            onArchive()
          }}
        >
          <Trash2 size={14} />
        </button>
      )}
    </div>
  )
}

function AddList({ onAdd }: { onAdd: (title: string) => Promise<void> }) {
  const [open, setOpen] = useState(false)
  const [title, setTitle] = useState('')
  const toast = useToast()
  async function submit(event: FormEvent) {
    event.preventDefault()
    try {
      await onAdd(title.trim())
      setTitle('')
      setOpen(false)
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }
  if (!open) {
    return (
      <button type="button" className="h-fit shrink-0 rounded-xl bg-column px-3 py-2 text-sm font-medium text-muted hover:text-ink" onClick={() => setOpen(true)}>
        <span className="inline-flex items-center gap-1"><Plus size={15} /> Add a list</span>
      </button>
    )
  }
  return (
    <form onSubmit={(event) => void submit(event)} className="h-fit w-[min(19rem,84vw)] shrink-0 rounded-xl bg-column p-3">
      <TextInput autoFocus value={title} onChange={(event) => setTitle(event.target.value)} placeholder="List name" aria-label="New list name" required />
      <div className="mt-2 flex gap-2">
        <Button type="submit" size="sm">Add list</Button>
        <Button size="sm" variant="ghost" onClick={() => setOpen(false)}>Cancel</Button>
      </div>
    </form>
  )
}

function ShareDialog({ board, onClose, onChanged }: { board: BoardPayload; onClose: () => void; onChanged: () => void }) {
  const toast = useToast()
  const members = new Set(board.members.map((member) => member.id))
  async function setVisibility(visibility: 'shop' | 'members') {
    try {
      await api(`/api/boards/${board.board.id}`, { method: 'PATCH', json: { visibility } })
      onChanged()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }
  async function toggle(user: User, on: boolean) {
    try {
      if (on) await api(`/api/boards/${board.board.id}/members`, { json: { userId: user.id } })
      else await api(`/api/boards/${board.board.id}/members/${user.id}`, { method: 'DELETE' })
      onChanged()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }
  return (
    <div className="fixed inset-0 z-30 grid place-items-end bg-ink/40 sm:place-items-center" onMouseDown={onClose}>
      <div className="max-h-[90dvh] w-full overflow-y-auto rounded-t-2xl bg-surface p-5 shadow-xl sm:max-w-md sm:rounded-2xl" onMouseDown={(event) => event.stopPropagation()}>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold">Sharing</h2>
          <button type="button" aria-label="Close" onClick={onClose} className="rounded p-1 hover:bg-surface-2"><X size={18} /></button>
        </div>
        <p className="mt-1 text-sm text-muted">A small shop usually leaves this open to everyone.</p>
        <div className="mt-4 space-y-2 text-sm">
          <label className="flex gap-2"><input type="radio" name="vis" checked={board.board.visibility === 'shop'} onChange={() => void setVisibility('shop')} /> Everyone in the shop</label>
          <label className="flex gap-2"><input type="radio" name="vis" checked={board.board.visibility === 'members'} onChange={() => void setVisibility('members')} /> Only people added here</label>
        </div>
        {board.board.visibility === 'members' && (
          <ul className="mt-4 space-y-1">
            {board.users.filter((user) => !user.disabled).map((user) => {
              const owner = board.members.some((member) => member.id === user.id && member.role === 'owner')
              const checked = owner || members.has(user.id)
              return (
                <li key={user.id}>
                  <label className="flex items-center gap-2 rounded-lg px-1 py-1 text-sm hover:bg-surface-2">
                    <input type="checkbox" checked={checked} disabled={owner} onChange={(event) => void toggle(user, event.target.checked)} />
                    <span>{user.displayName}</span>
                    {owner && <span className="text-xs text-muted">Owner</span>}
                  </label>
                </li>
              )
            })}
          </ul>
        )}
      </div>
    </div>
  )
}

function ArchiveDrawer({
  board,
  onClose,
  onChanged,
  onOpen,
}: {
  board: BoardPayload
  onClose: () => void
  onChanged: () => void
  onOpen: (id: string) => void
}) {
  const toast = useToast()
  const { user } = useAuth()
  const admin = Boolean(user?.isAdmin)
  const lists = board.lists.filter((list) => list.archived).sort(byPosition)
  const cards = board.cards.filter((card) => card.archived && !lists.some((list) => list.id === card.listId))
  async function act(path: string, method = 'POST') {
    try {
      await api(path, { method, json: method === 'DELETE' ? undefined : {} })
      onChanged()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }
  return (
    <div className="fixed inset-0 z-30 flex justify-end bg-ink/40" onMouseDown={onClose}>
      <aside className="h-full w-full max-w-md overflow-y-auto bg-surface p-5 shadow-xl" onMouseDown={(event) => event.stopPropagation()}>
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-semibold">Archived</h2>
          <button type="button" aria-label="Close" onClick={onClose} className="rounded p-1 hover:bg-surface-2"><X size={18} /></button>
        </div>
        <h3 className="mt-4 text-sm font-medium">Lists</h3>
        {lists.length === 0 && <p className="mt-1 text-sm text-muted">No archived lists.</p>}
        <ul className="mt-2 space-y-2">
          {lists.map((list) => (
            <li key={list.id} className="flex items-center justify-between gap-2 rounded-lg border border-line px-3 py-2">
              <span className="text-sm">{list.title}</span>
              {admin && (
                <span className="flex gap-2">
                  <Button size="sm" variant="soft" onClick={() => void act(`/api/lists/${list.id}/restore`)}>Restore</Button>
                  <Button size="sm" variant="ghost" className="text-danger" onClick={() => {
                    if (window.confirm(`Delete “${list.title}” and its cards forever?`)) void act(`/api/lists/${list.id}`, 'DELETE')
                  }}>Delete</Button>
                </span>
              )}
            </li>
          ))}
        </ul>
        <h3 className="mt-5 text-sm font-medium">Cards</h3>
        {cards.length === 0 && <p className="mt-1 text-sm text-muted">No archived cards on active lists.</p>}
        <ul className="mt-2 space-y-2">
          {cards.map((card) => (
            <li key={card.id} className="rounded-lg border border-line px-3 py-2">
              <button type="button" className="text-left text-sm font-medium hover:text-accent" onClick={() => onOpen(card.id)}>{card.title}</button>
              {admin && (
                <div className="mt-2 flex gap-2">
                  <Button size="sm" variant="soft" onClick={() => void act(`/api/cards/${card.id}/restore`)}>Restore</Button>
                  <Button size="sm" variant="ghost" className="text-danger" onClick={() => {
                    if (window.confirm(`Delete “${card.title}” forever? Attachments go with it.`)) void act(`/api/cards/${card.id}`, 'DELETE')
                  }}>Delete</Button>
                </div>
              )}
            </li>
          ))}
        </ul>
      </aside>
    </div>
  )
}
