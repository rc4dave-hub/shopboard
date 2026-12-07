import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, SelectHTMLAttributes, TextareaHTMLAttributes } from 'react'

export function cx(...parts: Array<string | false | null | undefined>) {
  return parts.filter(Boolean).join(' ')
}

const field =
  'w-full rounded-lg border border-line bg-surface px-3 py-2 text-sm text-ink outline-none ring-accent/30 placeholder:text-muted focus:border-accent focus:ring-2'

export function Button({
  variant = 'primary',
  size = 'md',
  className,
  type = 'button',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: 'primary' | 'ghost' | 'danger' | 'soft'; size?: 'sm' | 'md' }) {
  const styles = {
    primary: 'bg-accent text-accent-ink hover:brightness-110',
    ghost: 'bg-transparent text-ink hover:bg-surface-2',
    danger: 'bg-danger text-white hover:brightness-110',
    soft: 'bg-surface-2 text-ink hover:bg-line/70',
  }[variant]
  const sizes = size === 'sm' ? 'px-2.5 py-1 text-xs' : 'px-3 py-2 text-sm'
  return (
    <button
      type={type}
      className={cx('inline-flex items-center justify-center gap-1.5 rounded-lg font-medium transition disabled:opacity-50', styles, sizes, className)}
      {...props}
    />
  )
}

export function TextInput({ className, ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return <input className={cx(field, className)} {...props} />
}

export function TextArea({ className, ...props }: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return <textarea className={cx(field, 'min-h-28 resize-y', className)} {...props} />
}

export function Select({ className, ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return <select className={cx(field, className)} {...props} />
}

export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="block text-sm">
      <span className="mb-1 block font-medium">{label}</span>
      {children}
    </label>
  )
}

export function Mark({ className }: { className?: string }) {
  return (
    <span className={cx('inline-flex items-center gap-2 font-semibold tracking-tight', className)}>
      <svg viewBox="0 0 32 32" className="h-7 w-7" aria-hidden="true">
        <rect width="32" height="32" rx="8" className="fill-accent" />
        <rect x="6" y="7" width="5" height="18" rx="1.5" className="fill-accent-ink" />
        <rect x="13.5" y="7" width="5" height="12" rx="1.5" className="fill-accent-ink opacity-80" />
        <rect x="21" y="7" width="5" height="15" rx="1.5" className="fill-accent-ink opacity-65" />
      </svg>
      Shopboard
    </span>
  )
}
