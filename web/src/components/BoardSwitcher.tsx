import { ChevronDown } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link, useMatch } from 'react-router-dom'
import { api } from '../api.ts'
import { usePolling } from '../lib/poll.ts'
import type { BoardSummary, HomePayload } from '../types.ts'
import { cx } from './ui.tsx'

export function BoardSwitcher() {
  const match = useMatch('/b/:boardId')
  const currentId = match?.params.boardId ?? ''
  const [boards, setBoards] = useState<BoardSummary[]>([])
  const [revision, setRevision] = useState(0)
  const [menu, setMenu] = useState<'narrow' | 'more' | null>(null)
  const [overflows, setOverflows] = useState(false)
  const scroller = useRef<HTMLDivElement>(null)
  const root = useRef<HTMLDivElement>(null)

  async function load(rev = 0) {
    const data = await api<HomePayload>(rev ? `/api/sync?revision=${rev}` : '/api/boards')
    if (data.changed === false) return
    setBoards(data.boards ?? [])
    setRevision(data.revision)
  }

  useEffect(() => {
    void load().catch(() => {})
  }, [currentId])

  usePolling(() => {
    void load(revision).catch(() => {})
  }, 4000)

  useEffect(() => {
    const el = scroller.current
    if (!el) return
    const measure = () => setOverflows(el.scrollWidth > el.clientWidth + 1)
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    return () => observer.disconnect()
  }, [boards])

  useEffect(() => {
    const current = scroller.current?.querySelector('[aria-current="page"]')
    current?.scrollIntoView({ inline: 'nearest', block: 'nearest' })
  }, [currentId, boards])

  useEffect(() => {
    if (!menu) return
    const close = (event: MouseEvent) => {
      if (!root.current?.contains(event.target as Node)) setMenu(null)
    }
    document.addEventListener('mousedown', close)
    return () => document.removeEventListener('mousedown', close)
  }, [menu])

  if (boards.length === 0) return null
  const current = boards.find((board) => board.id === currentId)

  return (
    <div ref={root} className="min-w-0 flex-1">
      <div className="relative lg:hidden">
        <button
          type="button"
          className="flex w-full max-w-xs items-center justify-between gap-2 rounded-full border border-line bg-surface-2 px-3 py-1.5 text-left text-sm font-medium"
          aria-haspopup="menu"
          aria-expanded={menu === 'narrow'}
          aria-label="Switch board"
          onClick={() => setMenu((open) => (open === 'narrow' ? null : 'narrow'))}
        >
          <span className="truncate">{current?.title ?? 'Boards'}</span>
          <ChevronDown size={16} className="shrink-0 text-muted" />
        </button>
        {menu === 'narrow' && <BoardMenu boards={boards} currentId={currentId} onPick={() => setMenu(null)} />}
      </div>

      <div className="hidden min-w-0 items-center gap-1 lg:flex">
        <div
          ref={scroller}
          className="board-scroll flex min-w-0 flex-1 gap-1 overflow-x-auto"
          aria-label="Switch board"
        >
          {boards.map((board) => (
            <BoardChip key={board.id} board={board} current={board.id === currentId} />
          ))}
        </div>
        {overflows && (
          <div className="relative shrink-0">
            <button
              type="button"
              className="rounded-full px-2.5 py-1 text-sm text-muted hover:bg-surface-2 hover:text-ink"
              aria-haspopup="menu"
              aria-expanded={menu === 'more'}
              onClick={() => setMenu((open) => (open === 'more' ? null : 'more'))}
            >
              More
            </button>
            {menu === 'more' && <BoardMenu boards={boards} currentId={currentId} onPick={() => setMenu(null)} align="right" />}
          </div>
        )}
      </div>
    </div>
  )
}

function BoardChip({ board, current }: { board: BoardSummary; current: boolean }) {
  return (
    <Link
      to={`/b/${board.id}`}
      aria-current={current ? 'page' : undefined}
      title={board.title}
      className={cx(
        'shrink-0 max-w-44 truncate rounded-full px-3 py-1 text-sm',
        current ? 'bg-accent font-medium text-accent-ink' : 'bg-surface-2 text-ink hover:bg-line/60',
      )}
    >
      {board.title}
    </Link>
  )
}

function BoardMenu({
  boards,
  currentId,
  onPick,
  align = 'left',
}: {
  boards: BoardSummary[]
  currentId: string
  onPick: () => void
  align?: 'left' | 'right'
}) {
  return (
    <div
      role="menu"
      className={cx(
        'absolute z-30 mt-1 max-h-80 w-64 overflow-y-auto rounded-xl border border-line bg-surface p-1 shadow-lg',
        align === 'right' ? 'right-0' : 'left-0',
      )}
    >
      {boards.map((board) => {
        const current = board.id === currentId
        return (
          <Link
            key={board.id}
            to={`/b/${board.id}`}
            role="menuitem"
            aria-current={current ? 'page' : undefined}
            onClick={onPick}
            className={cx(
              'block truncate rounded-lg px-3 py-2 text-sm',
              current ? 'bg-accent font-medium text-accent-ink' : 'hover:bg-surface-2',
            )}
          >
            {board.title}
          </Link>
        )
      })}
    </div>
  )
}
