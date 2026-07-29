import type { ErroApi, TokensResponse } from '../types/api'

// Em dev, o Vite (vite.config.ts) faz proxy de /api -> http://localhost:8080.
// Em produção, ajuste VITE_API_URL no build ou sirva o frontend atrás do
// mesmo reverse proxy que atende /api (mais simples: mesma origem).
const API_BASE = import.meta.env.VITE_API_URL ?? '/api'

// ---- Estado dos tokens ----------------------------------------------------
//
// access_token fica só em memória (variável de módulo): nunca vai para
// localStorage, então some ao fechar a aba/recarregar — isso é aceitável
// porque ele tem TTL curto (15 min por padrão) e é sempre reobtido via
// refresh_token no boot da aplicação (ver AuthContext).
//
// refresh_token vai para localStorage, pois precisa sobreviver a reloads
// para manter a sessão. É rotativo (cada uso invalida o anterior — ver
// backend), o que limita o estrago de um refresh_token vazado a uma única
// troca. Uma versão mais endurecida guardaria isso num cookie httpOnly em
// vez de localStorage (imune a leitura via XSS) — trocar exigiria o
// backend emitir Set-Cookie em vez de devolver o token no corpo JSON;
// deixado como hardening futuro, fora do escopo desta fase.
const CHAVE_REFRESH_TOKEN = 'cortes-live:refresh_token'

let accessToken: string | null = null

export function getRefreshToken(): string | null {
  return localStorage.getItem(CHAVE_REFRESH_TOKEN)
}

function salvarTokens(tokens: TokensResponse) {
  accessToken = tokens.access_token
  localStorage.setItem(CHAVE_REFRESH_TOKEN, tokens.refresh_token)
}

export function limparTokens() {
  accessToken = null
  localStorage.removeItem(CHAVE_REFRESH_TOKEN)
}

export function getAccessToken(): string | null {
  return accessToken
}

// Chamado pelo AuthContext para reagir quando o client desiste de renovar
// a sessão (refresh_token expirado/revogado) — evita import circular entre
// api/client.ts e context/AuthContext.tsx.
let aoPerderSessao: (() => void) | null = null
export function registrarCallbackPerdaDeSessao(fn: () => void) {
  aoPerderSessao = fn
}

export class ApiError extends Error {
  status: number
  codigo: string

  constructor(status: number, codigo: string, mensagem: string) {
    super(mensagem)
    this.status = status
    this.codigo = codigo
  }
}

// Compartilhada entre requisições concorrentes: se 3 chamadas tomarem 401
// ao mesmo tempo, só uma bate em /auth/refresh — as outras esperam a mesma promise.
let refreshEmAndamento: Promise<boolean> | null = null

async function renovarSessao(): Promise<boolean> {
  const refreshToken = getRefreshToken()
  if (!refreshToken) return false

  if (!refreshEmAndamento) {
    refreshEmAndamento = (async () => {
      try {
        const resp = await fetch(`${API_BASE}/auth/refresh`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ refresh_token: refreshToken }),
        })
        if (!resp.ok) return false
        const tokens = (await resp.json()) as TokensResponse
        salvarTokens(tokens)
        return true
      } catch {
        return false
      } finally {
        refreshEmAndamento = null
      }
    })()
  }
  return refreshEmAndamento
}

interface Opcoes extends RequestInit {
  semAuth?: boolean // login/registrar/refresh não devem mandar (nem exigir) Authorization
}

async function request<T>(path: string, opcoes: Opcoes = {}): Promise<T> {
  const { semAuth, headers, ...resto } = opcoes

  const montarHeaders = (): HeadersInit => {
    const h = new Headers(headers)
    h.set('Content-Type', 'application/json')
    if (!semAuth && accessToken) h.set('Authorization', `Bearer ${accessToken}`)
    return h
  }

  let resp = await fetch(`${API_BASE}${path}`, { ...resto, headers: montarHeaders() })

  if (resp.status === 401 && !semAuth) {
    const renovou = await renovarSessao()
    if (renovou) {
      resp = await fetch(`${API_BASE}${path}`, { ...resto, headers: montarHeaders() })
    } else {
      limparTokens()
      aoPerderSessao?.()
    }
  }

  if (resp.status === 204) return undefined as T

  if (!resp.ok) {
    let codigo = 'erro_desconhecido'
    let mensagem = `Falha na requisição (HTTP ${resp.status})`
    try {
      const corpo = (await resp.json()) as ErroApi
      codigo = corpo.erro?.codigo ?? codigo
      mensagem = corpo.erro?.mensagem ?? mensagem
    } catch {
      // corpo não era JSON (ex.: erro de rede/proxy) — mantém a mensagem genérica
    }
    throw new ApiError(resp.status, codigo, mensagem)
  }

  return (await resp.json()) as T
}

export const api = {
  get: <T>(path: string, opcoes?: Opcoes) => request<T>(path, { ...opcoes, method: 'GET' }),
  post: <T>(path: string, body?: unknown, opcoes?: Opcoes) =>
    request<T>(path, { ...opcoes, method: 'POST', body: body ? JSON.stringify(body) : undefined }),
  delete: <T>(path: string, opcoes?: Opcoes) => request<T>(path, { ...opcoes, method: 'DELETE' }),
  salvarTokens,
  API_BASE,
}
