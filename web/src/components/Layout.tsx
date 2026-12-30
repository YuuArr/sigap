import { NavLink, Outlet, useNavigate } from 'react-router'
import type { Role } from '../api/types'
import { useAuth, useUser } from '../auth/AuthContext'
import { useLiveStatus } from '../live/LiveContext'
import { Icon, type IconName } from './Icon'

const ROLE_LABEL: Record<Role, string> = {
  karyawan: 'Karyawan',
  teknisi: 'Teknisi',
  admin: 'Admin',
}

interface NavItem {
  to: string
  label: string
  icon: IconName
  end?: boolean
}

function navFor(role: Role): NavItem[] {
  if (role === 'karyawan') {
    return [
      { to: '/saya', label: 'PC & tiket saya', icon: 'user' },
      { to: '/tiket/baru', label: 'Laporkan masalah', icon: 'plus' },
    ]
  }
  const items: NavItem[] = [
    { to: '/', label: 'Ringkasan', icon: 'home', end: true },
    { to: '/perangkat', label: 'Perangkat', icon: 'pc' },
    { to: '/tiket', label: 'Tiket', icon: 'ticket' },
  ]
  if (role === 'admin') items.push({ to: '/admin/token', label: 'Daftarkan PC', icon: 'key' })
  return items
}

export function Layout() {
  const user = useUser()
  const { logout } = useAuth()
  const live = useLiveStatus()
  const navigate = useNavigate()

  const signOut = async () => {
    try {
      await logout()
    } finally {
      navigate('/masuk', { replace: true })
    }
  }

  return (
    <div className="shell">
      <a className="skip-link" href="#isi">
        Lompat ke isi
      </a>
      <aside className="sidebar">
        <NavLink to={user.role === 'karyawan' ? '/saya' : '/'} className="brand">
          <span className="brand__mark" aria-hidden="true">
            MB
          </span>
          <span className="brand__name">
            Meja Bantu
            <span className="brand__org">{user.isDemo ? 'PT Sinar Nusantara' : 'Helpdesk TI'}</span>
          </span>
        </NavLink>
        <nav className="nav" aria-label="Menu utama">
          {navFor(user.role).map((item) => (
            <NavLink key={item.to} to={item.to} end={item.end ?? false}>
              <Icon name={item.icon} />
              {item.label}
            </NavLink>
          ))}
        </nav>
        <div className="account">
          <div className="account__who">
            <div className="account__name">{user.name}</div>
            <div className="account__role">
              {ROLE_LABEL[user.role]}
              {user.division ? `, ${user.division}` : ''}
            </div>
          </div>
          <button type="button" className="btn btn--small" onClick={signOut}>
            Keluar
          </button>
        </div>
      </aside>
      <div className="main">
        {live === 'down' && (
          <div className="offline-banner" role="status">
            <Icon name="plug" size={16} />
            Terputus, menyambung ulang…
          </div>
        )}
        {user.isDemo && (
          <p className="demo-strip">
            Anda memakai akun demo {ROLE_LABEL[user.role].toLowerCase()}. Data di-reset setiap malam.
          </p>
        )}
        <main id="isi" className="content" tabIndex={-1}>
          <Outlet />
        </main>
      </div>
    </div>
  )
}
