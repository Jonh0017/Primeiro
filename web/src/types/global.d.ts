// Tipos mínimos para as APIs de embed carregadas via <script> externo
// (YouTube IFrame API, Twitch Embed) — não existem @types oficiais
// completos para elas, então declaramos só o que este projeto usa.

interface YTPlayerOptions {
  videoId: string
  width?: string | number
  height?: string | number
  playerVars?: Record<string, unknown>
  events?: {
    onReady?: (event: { target: YTPlayer }) => void
    onStateChange?: (event: { data: number }) => void
  }
}

interface YTPlayer {
  seekTo(seconds: number, allowSeekAhead: boolean): void
  playVideo(): void
  pauseVideo(): void
  getCurrentTime(): number
  getDuration(): number
  destroy(): void
}

interface Window {
  YT?: {
    Player: new (elementId: string | HTMLElement, options: YTPlayerOptions) => YTPlayer
  }
  onYouTubeIframeAPIReady?: () => void
  Twitch?: {
    Player: new (
      elementId: string | HTMLElement,
      options: {
        video?: string
        channel?: string
        width?: string | number
        height?: string | number
        parent: string[]
      },
    ) => TwitchPlayerInstance
  }
}

interface TwitchPlayerInstance {
  seek(seconds: number): void
  play(): void
  pause(): void
  getCurrentTime(): number
  getDuration(): number
  addEventListener(event: string, callback: () => void): void
}
