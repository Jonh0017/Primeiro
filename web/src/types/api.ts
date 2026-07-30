// Espelha os DTOs JSON da API Go (internal/handlers/*.go). Mantido em um
// único arquivo por ora — se o número de tipos crescer muito na Fase 4,
// vale separar por domínio (auth.ts, cortes.ts, videos.ts).

export type Plataforma = 'youtube' | 'twitch'
export type Formato = 'horizontal' | 'vertical' | 'quadrado'
export type StatusCorte = 'pendente' | 'processando' | 'concluido' | 'erro'

export interface Usuario {
  id: string
  email: string
  nome: string
  plano: 'free' | 'pro'
}

export interface TokensResponse {
  usuario: Usuario
  access_token: string
  refresh_token: string
}

export interface VideoInfo {
  titulo: string
  duracao_segundos: number
  plataforma: Plataforma
  thumbnail_url: string
}

export interface Corte {
  id: string
  video_url: string
  plataforma: Plataforma
  titulo_original: string
  inicio: number
  fim: number
  duracao: number
  formato: Formato
  com_legenda: boolean
  com_marca_dagua: boolean
  status: StatusCorte
  progresso: number
  mensagem_erro?: string
  thumbnail_url?: string
  legenda_url?: string
  download_url?: string
  tamanho_bytes?: number
  tempo_processamento_ms?: number
  criado_em: string
  atualizado_em: string
  concluido_em?: string
}

export interface ListarCortesResponse {
  itens: Corte[]
  pagina: number
  por_pagina: number
  total: number
}

export interface CriarCorteResponse {
  job_id: string
  status: StatusCorte
}

export interface ErroApi {
  erro: {
    codigo: string
    mensagem: string
  }
}
