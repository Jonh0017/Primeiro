import { api } from './client'
import type { TokensResponse } from '../types/api'

export function registrar(email: string, senha: string, nome: string) {
  return api.post<TokensResponse>('/auth/registrar', { email, senha, nome }, { semAuth: true })
}

export function login(email: string, senha: string) {
  return api.post<TokensResponse>('/auth/login', { email, senha }, { semAuth: true })
}

export function refresh(refreshToken: string) {
  return api.post<TokensResponse>('/auth/refresh', { refresh_token: refreshToken }, { semAuth: true })
}

export function logout(refreshToken: string) {
  return api.post<void>('/auth/logout', { refresh_token: refreshToken }, { semAuth: true })
}

// URLs de redirecionamento direto do navegador (não são chamadas fetch) —
// o backend responde 302 para a tela de consentimento do provedor.
export function urlOAuth(provider: 'google' | 'twitch') {
  return `${api.API_BASE}/auth/oauth/${provider}`
}
