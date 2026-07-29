import { useEffect, useState } from 'react'
import { Navigate } from 'react-router-dom'
import { useAuth } from '../context/AuthContext'
import type { TokensResponse } from '../types/api'

// Destino do redirect feito por GET /auth/callback no backend (ver
// internal/handlers/oauth.go) depois de um login OAuth bem-sucedido. Os
// tokens vêm no fragmento da URL (#data=...), nunca na query string —
// fragmentos não são enviados ao servidor, então não aparecem em logs.
export function OAuthCallbackPage() {
  const { aplicarTokensExternos } = useAuth()
  const [estado, setEstado] = useState<'processando' | 'ok' | 'erro'>('processando')

  useEffect(() => {
    const hash = window.location.hash.replace(/^#/, '')
    const params = new URLSearchParams(hash)
    const dados = params.get('data')

    if (!dados) {
      setEstado('erro')
      return
    }
    try {
      const tokens = JSON.parse(dados) as TokensResponse
      aplicarTokensExternos(tokens)
      setEstado('ok')
    } catch {
      setEstado('erro')
    }
    // Limpa o fragmento da URL (tokens não devem ficar na barra de
    // endereço/histórico do navegador depois de aplicados).
    window.history.replaceState(null, '', window.location.pathname)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  if (estado === 'ok') return <Navigate to="/" replace />
  if (estado === 'erro') {
    return (
      <div className="mx-auto mt-16 max-w-sm text-center">
        <p className="text-red-600 dark:text-red-400">
          Não foi possível concluir o login social. Tente novamente.
        </p>
      </div>
    )
  }
  return <div className="mx-auto mt-16 max-w-sm text-center text-neutral-500">Concluindo login…</div>
}
