import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from 'react'
import { useExternalScript } from '../../hooks/useExternalScript'
import type { TwitchAlvo } from '../../lib/videoUrl'
import type { PlayerHandle } from './PlayerHandle'

interface Props {
  alvo: TwitchAlvo
  onDuracao?: (segundos: number) => void
}

export const TwitchPlayer = forwardRef<PlayerHandle, Props>(function TwitchPlayer({ alvo, onDuracao }, ref) {
  const scriptCarregado = useExternalScript('https://embed.twitch.tv/embed/v1.js')
  const containerRef = useRef<HTMLDivElement>(null)
  const playerRef = useRef<TwitchPlayerInstance | null>(null)
  const [carregando, setCarregando] = useState(true)

  useEffect(() => {
    if (!scriptCarregado || !containerRef.current || !window.Twitch) return

    const player = new window.Twitch.Player(containerRef.current, {
      ...(alvo.tipo === 'video' ? { video: alvo.id } : { channel: alvo.id }),
      width: '100%',
      height: '100%',
      parent: [window.location.hostname],
    })
    playerRef.current = player

    player.addEventListener('ready', () => {
      setCarregando(false)
      // VODs têm duração real; canais ao vivo não (o corte de live usa o
      // tempo decorrido, não uma duração total conhecida de antemão).
      const duracao = player.getDuration()
      if (duracao > 0) onDuracao?.(duracao)
    })

    return () => {
      playerRef.current = null
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [scriptCarregado, alvo.tipo, alvo.id])

  useImperativeHandle(ref, () => ({
    seekTo: (segundos) => playerRef.current?.seek(segundos),
    play: () => playerRef.current?.play(),
    pause: () => playerRef.current?.pause(),
    getCurrentTime: () => playerRef.current?.getCurrentTime() ?? 0,
  }))

  return (
    <div className="relative aspect-video w-full overflow-hidden rounded-lg bg-black">
      {carregando && (
        <div className="absolute inset-0 flex items-center justify-center text-sm text-neutral-400">
          Carregando player…
        </div>
      )}
      <div ref={containerRef} className="h-full w-full" />
    </div>
  )
})
