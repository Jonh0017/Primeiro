import { Link, Route, Routes } from 'react-router-dom'
import { useAuth } from './context/AuthContext'
import { ProtectedRoute } from './components/ProtectedRoute'
import { LoginPage } from './pages/LoginPage'
import { RegistrarPage } from './pages/RegistrarPage'
import { OAuthCallbackPage } from './pages/OAuthCallbackPage'
import { NovoCortePage } from './pages/NovoCortePage'
import { HistoricoPage } from './pages/HistoricoPage'
import { CorteDetalhePage } from './pages/CorteDetalhePage'

function Nav() {
  const { usuario, logout } = useAuth()

  return (
    <header className="border-b border-neutral-200 dark:border-neutral-800">
      <div className="mx-auto flex max-w-4xl items-center justify-between px-4 py-3">
        <Link to="/" className="text-lg font-semibold">
          Cortes de Live
        </Link>
        {usuario && (
          <nav className="flex items-center gap-4 text-sm">
            <Link to="/" className="hover:underline">
              Novo corte
            </Link>
            <Link to="/cortes" className="hover:underline">
              Meus cortes
            </Link>
            <span className="text-neutral-400">{usuario.nome}</span>
            <button onClick={() => logout()} className="text-red-600 hover:underline dark:text-red-400">
              Sair
            </button>
          </nav>
        )}
      </div>
    </header>
  )
}

export default function App() {
  return (
    <div className="min-h-screen">
      <Nav />
      <main className="mx-auto max-w-4xl px-4 py-8">
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/registrar" element={<RegistrarPage />} />
          <Route path="/oauth/callback" element={<OAuthCallbackPage />} />

          <Route
            path="/"
            element={
              <ProtectedRoute>
                <NovoCortePage />
              </ProtectedRoute>
            }
          />
          <Route
            path="/cortes"
            element={
              <ProtectedRoute>
                <HistoricoPage />
              </ProtectedRoute>
            }
          />
          <Route
            path="/cortes/:id"
            element={
              <ProtectedRoute>
                <CorteDetalhePage />
              </ProtectedRoute>
            }
          />
        </Routes>
      </main>
    </div>
  )
}
