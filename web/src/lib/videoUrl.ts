// Extrai os identificadores que os players embutidos (YouTube IFrame API,
// Twitch Player embed) precisam a partir da video_url que o usuário colou.
// A validação "de verdade" (plataforma suportada, etc.) já acontece no
// backend (internal/services/validacao.go) via POST /videos/info — aqui
// só extraímos o id pro embed, então falhas aqui não travam o fluxo, só
// impedem o preview visual (o formulário ainda funciona sem preview).

export function extrairIdYouTube(url: string): string | null {
  try {
    const u = new URL(url)
    if (u.hostname === 'youtu.be') return u.pathname.slice(1) || null
    if (u.pathname.startsWith('/live/')) return u.pathname.replace('/live/', '') || null
    if (u.pathname.startsWith('/shorts/')) return u.pathname.replace('/shorts/', '') || null
    return u.searchParams.get('v')
  } catch {
    return null
  }
}

export type TwitchAlvo = { tipo: 'video'; id: string } | { tipo: 'channel'; id: string }

export function extrairAlvoTwitch(url: string): TwitchAlvo | null {
  try {
    const u = new URL(url)
    const partes = u.pathname.split('/').filter(Boolean)
    if (partes[0] === 'videos' && partes[1]) return { tipo: 'video', id: partes[1] }
    if (partes[0]) return { tipo: 'channel', id: partes[0] }
    return null
  } catch {
    return null
  }
}
