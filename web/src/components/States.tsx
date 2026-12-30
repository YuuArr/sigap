import type { ReactNode } from 'react'
import type { ApiError } from '../api/client'

export function Loading({ label = 'Memuat data…' }: { label?: string }) {
  return (
    <p className="loading" role="status">
      {label}
    </p>
  )
}

export function ErrorBox({ error, onRetry }: { error: ApiError; onRetry?: () => void }) {
  return (
    <div className="alert" role="alert">
      {error.message}
      {onRetry && (
        <>
          {' '}
          <button type="button" className="btn btn--small" onClick={onRetry}>
            Coba lagi
          </button>
        </>
      )}
    </div>
  )
}

export function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="empty">
      <strong>{title}</strong>
      {children}
    </div>
  )
}

export function PageHead({ title, sub, actions }: { title: string; sub?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="page-head">
      <div>
        <h1>{title}</h1>
        {sub && <p className="page-head__sub">{sub}</p>}
      </div>
      {actions}
    </header>
  )
}
