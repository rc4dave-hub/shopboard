import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { Link, Navigate, useNavigate } from 'react-router-dom'
import { api, errorMessage } from '../api.ts'
import { useAuth } from '../auth.tsx'
import type { User } from '../types.ts'
import { Button, Field, Mark, TextInput } from '../components/ui.tsx'

type Meta = { hasUsers: boolean; registrationOpen: boolean }

export function LoginPage() {
  const { user, setUser } = useAuth()
  const navigate = useNavigate()
  const [meta, setMeta] = useState<Meta | null>(null)
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    void api<Meta>('/api/meta', { redirect: false }).then(setMeta).catch(() => setMeta({ hasUsers: true, registrationOpen: false }))
  }, [])

  if (user) return <Navigate to="/" replace />
  if (meta && !meta.hasUsers) return <Navigate to="/register" replace />

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const data = await api<{ user: User }>('/api/auth/login', { method: 'POST', json: { username, password }, redirect: false })
      setUser(data.user)
      navigate('/')
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <AuthFrame
      title="Sign in"
      subtitle="Jobs on the floor, in the order they actually move."
      footer={
        meta?.registrationOpen ? (
          <p className="text-sm text-muted">
            Need an account? <Link className="font-medium text-accent" to="/register">Register</Link>
          </p>
        ) : (
          <p className="text-sm text-muted">Ask an administrator if you need an account.</p>
        )
      }
    >
      <form onSubmit={(event) => void submit(event)} className="space-y-3">
        <Field label="Username">
          <TextInput autoComplete="username" value={username} onChange={(event) => setUsername(event.target.value)} required autoFocus />
        </Field>
        <Field label="Password">
          <TextInput type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} required />
        </Field>
        {error && <p className="text-sm text-danger">{error}</p>}
        <Button type="submit" className="w-full" disabled={busy}>Sign in</Button>
      </form>
    </AuthFrame>
  )
}

export function RegisterPage() {
  const { user, setUser } = useAuth()
  const navigate = useNavigate()
  const [meta, setMeta] = useState<Meta | null>(null)
  const [username, setUsername] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    void api<Meta>('/api/meta', { redirect: false }).then(setMeta).catch(() => setMeta({ hasUsers: true, registrationOpen: false }))
  }, [])

  if (user) return <Navigate to="/" replace />

  const first = meta ? !meta.hasUsers : false
  const closed = meta ? meta.hasUsers && !meta.registrationOpen : false

  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const data = await api<{ user: User }>('/api/auth/register', {
        method: 'POST',
        json: { username, displayName, password },
        redirect: false,
      })
      setUser(data.user)
      navigate('/')
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
    }
  }

  return (
    <AuthFrame
      title={first ? 'Set up Shopboard' : 'Create an account'}
      subtitle={first ? 'The first account becomes the administrator. Add the rest of the crew after you sign in.' : 'Use the name people on the floor will recognize.'}
      footer={<p className="text-sm text-muted">Already have an account? <Link className="font-medium text-accent" to="/login">Sign in</Link></p>}
    >
      {closed ? (
        <p className="text-sm">Registration is closed. Ask an administrator for an account.</p>
      ) : (
        <form onSubmit={(event) => void submit(event)} className="space-y-3">
          <Field label="Name">
            <TextInput value={displayName} onChange={(event) => setDisplayName(event.target.value)} placeholder="David" autoComplete="name" required autoFocus />
          </Field>
          <Field label="Username">
            <TextInput value={username} onChange={(event) => setUsername(event.target.value)} placeholder="david" autoComplete="username" required />
          </Field>
          <Field label="Password">
            <TextInput type="password" value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="new-password" minLength={8} required />
          </Field>
          <p className="text-xs text-muted">At least 8 characters. Usernames can use letters, numbers, dots, dashes, and underscores.</p>
          {error && <p className="text-sm text-danger">{error}</p>}
          <Button type="submit" className="w-full" disabled={busy || !meta}>{first ? 'Create administrator' : 'Create account'}</Button>
        </form>
      )}
    </AuthFrame>
  )
}

function AuthFrame({ title, subtitle, children, footer }: { title: string; subtitle: string; children: ReactNode; footer: ReactNode }) {
  return (
    <div className="grid min-h-dvh lg:grid-cols-2">
      <div className="hidden flex-col justify-between bg-ink p-10 text-surface lg:flex">
        <Mark className="text-surface [&_.fill-accent]:fill-teal-400" />
        <div>
          <p className="max-w-md text-3xl font-semibold leading-tight">Incoming, on the machine, out the door.</p>
          <p className="mt-3 max-w-sm text-sm text-surface/70">{subtitle}</p>
          <div className="mt-8 flex gap-3">
            {['Incoming', 'On machine', 'Inspection'].map((name, index) => (
              <div key={name} className="w-28 rounded-xl bg-white/10 p-3">
                <p className="text-xs font-medium text-white/80">{name}</p>
                <div className="mt-3 space-y-2">
                  <div className="h-8 rounded-md bg-white/15" />
                  {index !== 2 && <div className="h-8 rounded-md bg-white/10" />}
                </div>
              </div>
            ))}
          </div>
        </div>
        <p className="text-xs text-surface/50">A board for the shop. Nothing else.</p>
      </div>
      <div className="flex flex-col justify-center px-6 py-10">
        <div className="mx-auto w-full max-w-sm">
          <div className="mb-8 lg:hidden">
            <Mark />
          </div>
          <h1 className="mb-6 text-2xl font-semibold">{title}</h1>
          <p className="-mt-4 mb-6 text-sm text-muted lg:hidden">{subtitle}</p>
          {children}
          <div className="mt-6">{footer}</div>
        </div>
      </div>
    </div>
  )
}
