import { useEffect, useState, type FormEvent } from 'react'
import { Navigate } from 'react-router-dom'
import { api, errorMessage } from '../api.ts'
import { useAuth } from '../auth.tsx'
import { useToast } from '../toast.tsx'
import type { User } from '../types.ts'
import { Button, Field, TextInput } from '../components/ui.tsx'

export function AdminPage() {
  const { user } = useAuth()
  const toast = useToast()
  const [users, setUsers] = useState<User[]>([])
  const [open, setOpen] = useState(true)
  const [loaded, setLoaded] = useState(false)
  const [username, setUsername] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')
  const [isAdmin, setIsAdmin] = useState(false)

  async function load() {
    const [people, settings] = await Promise.all([
      api<{ users: User[] }>('/api/users'),
      api<{ registrationOpen: boolean }>('/api/settings'),
    ])
    setUsers(people.users)
    setOpen(settings.registrationOpen)
    setLoaded(true)
  }

  useEffect(() => {
    if (user?.isAdmin) {
      void load().catch((err: unknown) => toast.error(errorMessage(err)))
    }
  }, [user?.isAdmin])

  if (!user?.isAdmin) return <Navigate to="/" replace />

  async function toggleRegistration(next: boolean) {
    try {
      const data = await api<{ registrationOpen: boolean }>('/api/settings', { method: 'PATCH', json: { registrationOpen: next } })
      setOpen(data.registrationOpen)
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  async function addUser(event: FormEvent) {
    event.preventDefault()
    try {
      await api('/api/users', { json: { username, displayName, password, isAdmin } })
      setUsername('')
      setDisplayName('')
      setPassword('')
      setIsAdmin(false)
      toast.push('Account created')
      await load()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  async function patch(id: string, body: Record<string, unknown>) {
    try {
      await api(`/api/users/${id}`, { method: 'PATCH', json: body })
      await load()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  async function remove(person: User) {
    if (!window.confirm(`Remove ${person.displayName}? Their comments stay, with the name detached.`)) return
    try {
      await api(`/api/users/${person.id}`, { method: 'DELETE' })
      await load()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto max-w-3xl space-y-6 px-4 py-6">
        <div>
          <h1 className="text-2xl font-semibold">People and settings</h1>
          <p className="mt-1 text-sm text-muted">Accounts for the crew. Turn off registration once everyone has one.</p>
        </div>

        <section className="rounded-2xl border border-line bg-surface p-4 shadow-sm">
          <label className="flex items-start gap-3">
            <input type="checkbox" className="mt-1" checked={open} onChange={(event) => void toggleRegistration(event.target.checked)} />
            <span>
              <span className="font-medium">Allow new accounts</span>
              <span className="mt-0.5 block text-sm text-muted">When this is off, only an administrator can add people.</span>
            </span>
          </label>
        </section>

        <section className="rounded-2xl border border-line bg-surface p-4 shadow-sm">
          <h2 className="font-semibold">Export</h2>
          <p className="mt-1 text-sm text-muted">
            Download a JSON copy of boards, cards, and people. It does not include passwords or attachment files. For a full backup, snapshot the data folder on the server.
          </p>
          <a href="/api/admin/export" className="mt-3 inline-flex rounded-lg bg-accent px-3 py-2 text-sm font-medium text-accent-ink">
            Download JSON
          </a>
        </section>

        <section className="rounded-2xl border border-line bg-surface p-4 shadow-sm">
          <h2 className="font-semibold">Add someone</h2>
          <form onSubmit={(event) => void addUser(event)} className="mt-3 grid gap-3 sm:grid-cols-2">
            <Field label="Name"><TextInput value={displayName} onChange={(event) => setDisplayName(event.target.value)} required /></Field>
            <Field label="Username"><TextInput value={username} onChange={(event) => setUsername(event.target.value)} required /></Field>
            <Field label="Password"><TextInput type="password" value={password} onChange={(event) => setPassword(event.target.value)} minLength={8} required /></Field>
            <label className="flex items-end gap-2 pb-2 text-sm">
              <input type="checkbox" checked={isAdmin} onChange={(event) => setIsAdmin(event.target.checked)} />
              Administrator
            </label>
            <div className="sm:col-span-2">
              <Button type="submit">Add account</Button>
            </div>
          </form>
        </section>

        <section className="overflow-hidden rounded-2xl border border-line bg-surface shadow-sm">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[40rem] text-left text-sm">
              <thead className="border-b border-line text-xs text-muted">
                <tr>
                  <th className="px-4 py-2 font-medium">Name</th>
                  <th className="px-4 py-2 font-medium">Username</th>
                  <th className="px-4 py-2 font-medium">Role</th>
                  <th className="px-4 py-2 font-medium">Status</th>
                  <th className="px-4 py-2 font-medium">Actions</th>
                </tr>
              </thead>
              <tbody>
                {loaded && users.map((person) => (
                  <tr key={person.id} className="border-b border-line last:border-0">
                    <td className="px-4 py-3 font-medium">{person.displayName}</td>
                    <td className="px-4 py-3 text-muted">{person.username}</td>
                    <td className="px-4 py-3">{person.isAdmin ? 'Admin' : 'Member'}</td>
                    <td className="px-4 py-3">{person.disabled ? 'Disabled' : 'Active'}</td>
                    <td className="px-4 py-3">
                      <div className="flex flex-wrap gap-2">
                        <Button size="sm" variant="soft" onClick={() => void patch(person.id, { isAdmin: !person.isAdmin })}>
                          {person.isAdmin ? 'Remove admin' : 'Make admin'}
                        </Button>
                        <Button size="sm" variant="soft" onClick={() => void patch(person.id, { disabled: !person.disabled })}>
                          {person.disabled ? 'Enable' : 'Disable'}
                        </Button>
                        <Button
                          size="sm"
                          variant="soft"
                          onClick={() => {
                            const next = window.prompt(`New password for ${person.username}`)
                            if (next) void patch(person.id, { password: next })
                          }}
                        >
                          Reset password
                        </Button>
                        {person.id !== user.id && (
                          <Button size="sm" variant="ghost" className="text-danger" onClick={() => void remove(person)}>
                            Remove
                          </Button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      </div>
    </div>
  )
}
