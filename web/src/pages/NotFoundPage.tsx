import { Link } from 'react-router'
import { homeFor } from '../nav'
import { useUser } from '../auth/AuthContext'
import { Empty } from '../components/States'

export function NotFoundPage() {
  const user = useUser()
  return (
    <div className="panel">
      <Empty title="Halaman tidak ditemukan">
        <p>
          Alamat ini tidak ada atau Anda tidak punya akses. <Link to={homeFor(user.role)}>Kembali ke beranda</Link>
        </p>
      </Empty>
    </div>
  )
}
