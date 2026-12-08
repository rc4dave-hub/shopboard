import { createContext, useCallback, useContext, useMemo, useState, type ReactNode } from 'react'

type ToastAction = { label: string; onClick: () => void }

type Toast = { id: number; message: string; tone: 'error' | 'ok'; action?: ToastAction }

type ToastApi = {
  push: (message: string, tone?: Toast['tone'], action?: ToastAction) => void
  error: (message: string) => void
}

const Ctx = createContext<ToastApi | null>(null)

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([])
  const dismiss = useCallback((id: number) => {
    setToasts((current) => current.filter((toast) => toast.id !== id))
  }, [])
  const push = useCallback((message: string, tone: Toast['tone'] = 'ok', action?: ToastAction) => {
    const id = Date.now() + Math.random()
    setToasts((current) => [...current, { id, message, tone, action }])
    window.setTimeout(() => dismiss(id), action ? 6000 : 4200)
  }, [dismiss])
  const api = useMemo<ToastApi>(() => ({ push, error: (message) => push(message, 'error') }), [push])
  return (
    <Ctx.Provider value={api}>
      {children}
      <div className="pointer-events-none fixed inset-x-0 bottom-4 z-50 flex flex-col items-center gap-2 px-4">
        {toasts.map((toast) => (
          <div
            key={toast.id}
            className={`pointer-events-auto max-w-md rounded-lg px-3 py-2 text-sm shadow-lg ${
              toast.tone === 'error' ? 'bg-danger text-white' : 'bg-ink text-surface'
            }`}
          >
            <span>{toast.message}</span>
            {toast.action && (
              <button
                type="button"
                className="ml-3 font-semibold underline"
                onClick={() => {
                  dismiss(toast.id)
                  toast.action?.onClick()
                }}
              >
                {toast.action.label}
              </button>
            )}
          </div>
        ))}
      </div>
    </Ctx.Provider>
  )
}

export function useToast() {
  const ctx = useContext(Ctx)
  if (!ctx) throw new Error('useToast outside provider')
  return ctx
}
