import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { api, setCsrfToken, setUnauthorizedHandler } from '../api/client'
import type { Role, Session, User } from '../api/types'

interface AuthValue {
  /** undefined while the session is being checked, null when signed out. */
  user: User | null | undefined
  demoEnabled: boolean
  login: (email: string, password: string) => Promise<User>
  demoLogin: (role: Role) => Promise<User>
  logout: () => Promise<void>
}

const AuthContext = createContext<AuthValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null | undefined>(undefined)
  const [demoEnabled, setDemoEnabled] = useState(false)

  const accept = useCallback((s: Session) => {
    setCsrfToken(s.csrfToken)
    setUser(s.user)
    return s.user
  }, [])

  const signedOut = useCallback(() => {
    setCsrfToken('')
    setUser(null)
  }, [])

  useEffect(() => {
    setUnauthorizedHandler(signedOut)
    api
      .get<Session>('/api/me')
      .then(accept)
      // 401 means signed out; a network failure also shows the login page.
      .catch(signedOut)
    api
      .get<{ demo: boolean }>('/api/config')
      .then((c) => setDemoEnabled(c.demo))
      .catch(() => setDemoEnabled(false))
    return () => setUnauthorizedHandler(null)
  }, [accept, signedOut])

  const value = useMemo<AuthValue>(
    () => ({
      user,
      demoEnabled,
      login: (email, password) => api.post<Session>('/api/login', { email, password }).then(accept),
      demoLogin: (role) => api.post<Session>('/api/login/demo', { role }).then(accept),
      logout: async () => {
        try {
          await api.post('/api/logout')
        } finally {
          signedOut()
        }
      },
    }),
    [user, demoEnabled, accept, signedOut],
  )
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthValue {
  const v = useContext(AuthContext)
  if (!v) throw new Error('useAuth needs AuthProvider')
  return v
}

/** useUser returns the signed-in user; only for pages behind the login guard. */
export function useUser(): User {
  const { user } = useAuth()
  if (!user) throw new Error('useUser needs a signed-in user')
  return user
}

export function isStaff(u: User): boolean {
  return u.role === 'teknisi' || u.role === 'admin'
}
