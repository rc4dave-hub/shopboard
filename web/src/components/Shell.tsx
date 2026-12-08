import { LogOut, Moon, Settings, Sun } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { Link, Navigate, Outlet, useNavigate } from 'react-router-dom'
import { api, errorMessage } from '../api.ts'
import { useAuth } from '../auth.tsx'
import { useTheme } from '../theme.tsx'
import { useToast } from '../toast.tsx'
import { initials } from '../lib/format.ts'
import { BoardSwitcher } from './BoardSwitcher.tsx'
import { Button, Mark, TextInput } from './ui.tsx'

export function Shell() {
  const { user, loading } = useAuth()
  if (loading) {
    return <div className="grid h-dvh place-items-center text-sm text-muted">Opening Shopboard…</div>
  }
  if (!user) return <Navigate to="/login" replace />
  return (
    <div className="flex h-dvh flex-col">
      <header className="flex shrink-0 items-center gap-3 border-b border-line bg-surface/90 px-3 py-2 backdrop-blur sm:px-4">
        <Link to="/" className="shrink-0 rounded-md" aria-label="All boards">
          <Mark />
        </Link>
        <BoardSwitcher />
        <div className="ml-auto flex shrink-0 items-center gap-1">
          {user.isAdmin && (
            <Link to="/admin" className="rounded-lg p-2 text-muted hover:bg-surface-2 hover:text-ink" aria-label="People and settings">
              <Settings size={18} />
            </Link>
          )}
          <ThemeButton />
          <UserMenu />
        </div>
      </header>
      <div className="min-h-0 flex-1">
        <Outlet />
      </div>
    </div>
  )
}

function ThemeButton() {
  const { theme, toggle } = useTheme()
  const dark = theme === 'dark' || (theme === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches)
  return (
    <button type="button" className="rounded-lg p-2 text-muted hover:bg-surface-2 hover:text-ink" onClick={toggle} aria-label={dark ? 'Switch to light mode' : 'Switch to dark mode'}>
      {dark ? <Sun size={18} /> : <Moon size={18} />}
    </button>
  )
}

function UserMenu() {
  const { user, logout } = useAuth()
  const toast = useToast()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [passwordOpen, setPasswordOpen] = useState(false)
  if (!user) return null
  return (
    <div className="relative">
      <button
        type="button"
        className="flex items-center gap-2 rounded-lg py-1 pr-2 pl-1 hover:bg-surface-2"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
        aria-haspopup="menu"
      >
        <span className="grid h-8 w-8 place-items-center rounded-full bg-accent text-xs font-semibold text-accent-ink">{initials(user.displayName)}</span>
        <span className="hidden text-left text-sm leading-tight sm:block">
          <span className="block font-medium">{user.displayName}</span>
          <span className="block text-xs text-muted">{user.isAdmin ? 'Administrator' : user.username}</span>
        </span>
      </button>
      {open && (
        <div className="absolute right-0 z-20 mt-1 w-56 rounded-xl border border-line bg-surface p-1 shadow-lg" role="menu">
          <button
            type="button"
            className="block w-full rounded-lg px-3 py-2 text-left text-sm hover:bg-surface-2"
            onClick={() => {
              setOpen(false)
              setPasswordOpen(true)
            }}
          >
            Change password
          </button>
          <button
            type="button"
            className="flex w-full items-center gap-2 rounded-lg px-3 py-2 text-left text-sm hover:bg-surface-2"
            onClick={() => {
              void logout()
                .then(() => navigate('/login'))
                .catch((err: unknown) => toast.error(errorMessage(err)))
            }}
          >
            <LogOut size={15} /> Sign out
          </button>
        </div>
      )}
      {passwordOpen && <PasswordDialog onClose={() => setPasswordOpen(false)} />}
    </div>
  )
}

function PasswordDialog({ onClose }: { onClose: () => void }) {
  const toast = useToast()
  const navigate = useNavigate()
  const { setUser } = useAuth()
  const [currentPassword, setCurrent] = useState('')
  const [newPassword, setNext] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    try {
      await api('/api/auth/password', { method: 'POST', json: { currentPassword, newPassword }, redirect: false })
      setUser(null)
      toast.push('Password changed. Sign in again.')
      navigate('/login')
    } catch (err) {
      toast.error(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <div className="fixed inset-0 z-40 grid place-items-center bg-ink/40 p-4" onMouseDown={onClose}>
      <form className="w-full max-w-sm rounded-2xl bg-surface p-5 shadow-xl" onMouseDown={(event) => event.stopPropagation()} onSubmit={(event) => void submit(event)}>
        <h2 className="text-lg font-semibold">Change password</h2>
        <p className="mt-1 text-sm text-muted">You will be signed out of every device, including this one.</p>
        <TextInput className="mt-4" type="password" autoComplete="current-password" placeholder="Current password" value={currentPassword} onChange={(event) => setCurrent(event.target.value)} required />
        <TextInput className="mt-2" type="password" autoComplete="new-password" placeholder="New password" value={newPassword} onChange={(event) => setNext(event.target.value)} required minLength={8} />
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>Cancel</Button>
          <Button type="submit" disabled={busy}>Save password</Button>
        </div>
      </form>
    </div>
  )
}
