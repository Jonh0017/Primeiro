import { useMemo, useRef, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation } from '@tanstack/react-query'
import { obterInfoVideo } from '../api/videos'
import { criarCorte } from '../api/cortes'
import { ApiError } from '../api/client'
import { extrairAlvoTwitch, extrairIdYouTube } from '../lib/videoUrl'
import { YouTubePlayer } from '../components/players/YouTubePlayer'
import { TwitchPlayer } from '../components/players/TwitchPlayer'
import type { PlayerHandle } from '../components/players/PlayerHandle'
import { TimelineSelector } from '../components/TimelineSelector'
import type { Formato, VideoInfo } from '../types/api'

const FORMATOS: { valor: Formato; rotulo: string; proporcao: string }[] = [
  { valor: 'horizontal', rotulo: 'Horizontal', proporcao: '16:9 · YouTube' },
  { valor: 'vertical', rotulo: 'Vertical', proporcao: '9:16 · Shorts/Reels/TikTok' },
  { valor: 'quadrado', rotulo: 'Quadrado', proporcao: '1:1' },
]

export function NovoCortePage() {
  const navigate = useNavigate()
  const [videoUrl, setVideoUrl] = useState('')
  const [info, setInfo] = useState<VideoInfo | null>(null)
  const [inicio, setInicio] = useState(0)
  const [fim, setFim] = useState(30)
  const [formato, setFormato] = useState<Formato>('horizontal')
  const [comLegenda, setComLegenda] = useState(false)
  const [comMarcaDagua, setComMarcaDagua] = useState(false)
  const playerRef = useRef<PlayerHandle>(null)

  const buscarInfo = useMutation({
    mutationFn: obterInfoVideo,
    onSuccess: (dados) => {
      setInfo(dados)
      const fimInicial = Math.min(30, dados.duracao_segundos || 30)
      setInicio(0)
      setFim(fimInicial || 30)
    },
  })

  const criar = useMutation({
    mutationFn: criarCorte,
    onSuccess: (resp) => navigate(`/cortes/${resp.job_id}`),
  })

  const idYouTube = useMemo(() => (info?.plataforma === 'youtube' ? extrairIdYouTube(videoUrl) : null), [info, videoUrl])
  const alvoTwitch = useMemo(() => (info?.plataforma === 'twitch' ? extrairAlvoTwitch(videoUrl) : null), [info, videoUrl])

  function aoBuscar(e: FormEvent) {
    e.preventDefault()
    setInfo(null)
    buscarInfo.mutate(videoUrl)
  }

  function aoCriar(e: FormEvent) {
    e.preventDefault()
    criar.mutate({
      video_url: videoUrl,
      inicio,
      fim,
      formato,
      com_legenda: comLegenda,
      com_marca_dagua: comMarcaDagua,
    })
  }

  return (
    <div className="mx-auto max-w-3xl">
      <h1 className="mb-6 text-2xl font-semibold">Novo corte</h1>

      <form onSubmit={aoBuscar} className="flex gap-2">
        <input
          type="url"
          required
          placeholder="Cole a URL de uma live/VOD do YouTube ou Twitch"
          value={videoUrl}
          onChange={(e) => setVideoUrl(e.target.value)}
          className="flex-1 rounded-md border border-neutral-300 px-3 py-2 dark:border-neutral-700 dark:bg-neutral-900"
        />
        <button
          type="submit"
          disabled={buscarInfo.isPending}
          className="rounded-md bg-neutral-900 px-4 py-2 font-medium text-white disabled:opacity-50 dark:bg-neutral-100 dark:text-neutral-900"
        >
          {buscarInfo.isPending ? 'Buscando…' : 'Buscar'}
        </button>
      </form>

      {buscarInfo.isError && (
        <p className="mt-2 text-sm text-red-600 dark:text-red-400">
          {buscarInfo.error instanceof ApiError ? buscarInfo.error.message : 'Não foi possível buscar o vídeo.'}
        </p>
      )}

      {info && (
        <form onSubmit={aoCriar} className="mt-6 flex flex-col gap-6">
          <div>
            <h2 className="mb-2 truncate text-lg font-medium">{info.titulo}</h2>

            {idYouTube && <YouTubePlayer ref={playerRef} videoId={idYouTube} />}
            {alvoTwitch && <TwitchPlayer ref={playerRef} alvo={alvoTwitch} />}
            {!idYouTube && !alvoTwitch && (
              <p className="text-sm text-neutral-500">Não foi possível identificar o vídeo para preview.</p>
            )}
          </div>

          <TimelineSelector
            duracaoTotal={info.duracao_segundos || fim}
            inicio={inicio}
            fim={fim}
            onChange={(i, f) => {
              setInicio(i)
              setFim(f)
            }}
            onArrastar={(segundos) => playerRef.current?.seekTo(segundos)}
            obterTempoAtualDoPlayer={() => playerRef.current?.getCurrentTime() ?? 0}
          />

          <div>
            <span className="mb-2 block text-sm font-medium">Formato de saída</span>
            <div className="grid grid-cols-3 gap-2">
              {FORMATOS.map((f) => (
                <button
                  key={f.valor}
                  type="button"
                  onClick={() => setFormato(f.valor)}
                  className={`rounded-md border px-3 py-2 text-left text-sm transition-colors ${
                    formato === f.valor
                      ? 'border-brand-600 bg-brand-50 dark:bg-brand-500/10'
                      : 'border-neutral-300 dark:border-neutral-700'
                  }`}
                >
                  <div className="font-medium">{f.rotulo}</div>
                  <div className="text-xs text-neutral-500">{f.proporcao}</div>
                </button>
              ))}
            </div>
          </div>

          <div className="flex flex-col gap-2 text-sm">
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={comLegenda} onChange={(e) => setComLegenda(e.target.checked)} />
              Gerar legendas automáticas (queimadas no vídeo)
            </label>
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={comMarcaDagua} onChange={(e) => setComMarcaDagua(e.target.checked)} />
              Aplicar marca d'água
            </label>
            <p className="text-xs text-neutral-500">
              Esses dois recursos dependem de configuração no servidor — se não estiverem disponíveis, a criação do
              corte retorna um erro explicando o que falta.
            </p>
          </div>

          {criar.isError && (
            <p className="text-sm text-red-600 dark:text-red-400">
              {criar.error instanceof ApiError ? criar.error.message : 'Não foi possível criar o corte.'}
            </p>
          )}

          <button
            type="submit"
            disabled={criar.isPending}
            className="bg-brand-600 hover:bg-brand-700 self-start rounded-md px-6 py-2 font-medium text-white disabled:opacity-50"
          >
            {criar.isPending ? 'Criando corte…' : 'Criar corte'}
          </button>
        </form>
      )}
    </div>
  )
}
