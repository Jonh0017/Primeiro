import { api } from './client'
import type { VideoInfo } from '../types/api'

export function obterInfoVideo(videoUrl: string) {
  return api.post<VideoInfo>('/videos/info', { video_url: videoUrl })
}
