// Interface comum entre YouTubePlayer e TwitchPlayer — o resto do app
// (TimelineSelector, NovoCortePage) fala só com isto, sem saber qual dos
// dois embeds está por trás.
export interface PlayerHandle {
  seekTo(segundos: number): void
  play(): void
  pause(): void
  getCurrentTime(): number
}
