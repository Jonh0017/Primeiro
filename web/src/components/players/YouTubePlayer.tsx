import { forwardRef, useEffect, useImperativeHandle, useRef, useState } from 'react'
import { useYouTubeIframeApi } from '../../hooks/useYouTubeIframeApi'
import type { PlayerHandle } from './PlayerHandle'

interface Props {
  videoId: string
  onDuracao?: (segundos: number) => void
}

export const YouTubePlayer = forwardRef<PlayerHandle, Props>(function YouTubePlayer(
  { videoId, onDuracao },
  ref,
) {
  const apiPronta = useYouTubeIframeApi()
  const containerRef = useRef<HTMLDivElement>(null)
  const playerRef = useRef<YTPlayer | null>(null)
  const [carregando, setCarregando] = useState(true)

  useEffect(() => {
    if (!apiPronta || !containerRef.current || !window.YT) return

    const player = new window.YT.Player(containerRef.current, {
      videoId,
      width: '100%',
      height: '100%',
      playerVars: { modestbranding: 1, rel: 0 },
      events: {
        onReady: (evento) => {
          setCarregando(false)
          onDuracao?.(evento.target.getDuration())
        },
      },
    })
    playerRef.current = player

    return () => player.destroy()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [apiPronta, videoId])

  useImperativeHandle(ref, () => ({
    seekTo: (segundos) => playerRef.current?.seekTo(segundos, true),
    play: () => playerRef.current?.playVideo(),
    pause: () => playerRef.current?.pauseVideo(),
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
