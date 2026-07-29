import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import * as authApi from '../api/auth'
import { api, getRefreshToken, limparTokens, registrarCallbackPerdaDeSessao } from '../api/client'
import type { TokensResponse, Usuario } from '../types/api'

interface AuthContextValue {
  usuario: Usuario | null
  carregando: boolean
  login: (email: string, senha: string) => Promise<void>
  registrar: (email: string, senha: string, nome: string) => Promise<void>
  logout: () => Promise<void>
  // Usado pela OAuthCallbackPage: os tokens já vieram prontos do backend
  // (redirect com o par no fragmento da URL), só precisam ser aplicados.
  aplicarTokensExternos: (tokens: TokensResponse) => void
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [usuario, setUsuario] = useState<Usuario | null>(null)
  // Começa "carregando" porque, no boot da aplicação, ainda não sabemos se
  // o refresh_token guardado no localStorage é válido — só depois de
  // tentar renová-lo é que sabemos se o usuário está logado ou não.
  const [carregando, setCarregando] = useState(true)

  useEffect(() => {
    registrarCallbackPerdaDeSessao(() => setUsuario(null))

    const refreshToken = getRefreshToken()
    if (!refreshToken) {
      setCarregando(false)
      return
    }

    authApi
      .refresh(refreshToken)
      .then((tokens) => {
        // api.post já não salva os tokens sozinho para chamadas semAuth —
        // fazemos isso explicitamente aqui e no login/registrar.
        applyTokens(tokens.usuario, tokens.access_token, tokens.refresh_token)
      })
      .catch(() => limparTokens())
      .finally(() => setCarregando(false))
  }, [])

  function applyTokens(u: Usuario, accessToken: string, refreshToken: string) {
    api.salvarTokens({ usuario: u, access_token: accessToken, refresh_token: refreshToken })
    setUsuario(u)
  }

  async function login(email: string, senha: string) {
    const tokens = await authApi.login(email, senha)
    applyTokens(tokens.usuario, tokens.access_token, tokens.refresh_token)
  }

  async function registrar(email: string, senha: string, nome: string) {
    const tokens = await authApi.registrar(email, senha, nome)
    applyTokens(tokens.usuario, tokens.access_token, tokens.refresh_token)
  }

  async function logout() {
    const refreshToken = getRefreshToken()
    limparTokens()
    setUsuario(null)
    if (refreshToken) {
      // Best-effort: se a chamada falhar, o token já foi apagado
      // localmente e vai expirar sozinho no backend.
      authApi.logout(refreshToken).catch(() => {})
    }
  }

  function aplicarTokensExternos(tokens: TokensResponse) {
    applyTokens(tokens.usuario, tokens.access_token, tokens.refresh_token)
  }

  return (
    <AuthContext.Provider
      value={{ usuario, carregando, login, registrar, logout, aplicarTokensExternos }}
    >
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth precisa estar dentro de <AuthProvider>')
  return ctx
}
