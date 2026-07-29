import { api, getAccessToken } from './client'
import type { Corte, CriarCorteResponse, Formato, ListarCortesResponse, StatusCorte } from '../types/api'

export interface CriarCorteInput {
  video_url: string
  inicio: number
  fim: number
  formato: Formato
  com_legenda: boolean
  com_marca_dagua: boolean
}

export function criarCorte(input: CriarCorteInput) {
  return api.post<CriarCorteResponse>('/cortes', input)
}

export function listarCortes(pagina: number, status?: StatusCorte) {
  const params = new URLSearchParams({ pagina: String(pagina), por_pagina: '20' })
  if (status) params.set('status', status)
  return api.get<ListarCortesResponse>(`/cortes?${params.toString()}`)
}

export function buscarCorte(id: string) {
  return api.get<Corte>(`/cortes/${id}`)
}

export function deletarCorte(id: string) {
  return api.delete<void>(`/cortes/${id}`)
}

// Usado num <a href> normal (navegação real do navegador), não via fetch —
// por isso o token vai na query string: é a mesma limitação do SSE (ver
// internal/middleware/jwtauth.go), aqui para evitar lidar com CORS ao
// seguir manualmente o redirect 302 para o storage.
export function urlDownload(id: string) {
  return `${api.API_BASE}/cortes/${id}/download?access_token=${encodeURIComponent(getAccessToken() ?? '')}`
}

export function urlStream(id: string) {
  return `${api.API_BASE}/cortes/${id}/stream?access_token=${encodeURIComponent(getAccessToken() ?? '')}`
}
