import { useEffect, useState } from 'react'

// A IFrame API do YouTube não dispara "onload" do <script> quando está
// pronta pra uso — ela chama um callback global (window.onYouTubeIframeAPIReady)
// depois de terminar sua própria inicialização assíncrona. Por isso este
// loader é dedicado, em vez de reusar o useExternalScript genérico.
let promiseCompartilhada: Promise<void> | null = null

function carregar(): Promise<void> {
  if (window.YT?.Player) return Promise.resolve()
  if (!promiseCompartilhada) {
    promiseCompartilhada = new Promise((resolve) => {
      const anterior = window.onYouTubeIframeAPIReady
      window.onYouTubeIframeAPIReady = () => {
        anterior?.()
        resolve()
      }
      const tag = document.createElement('script')
      tag.src = 'https://www.youtube.com/iframe_api'
      tag.async = true
      document.head.appendChild(tag)
    })
  }
  return promiseCompartilhada
}

export function useYouTubeIframeApi(): boolean {
  const [pronto, setPronto] = useState(!!window.YT?.Player)

  useEffect(() => {
    let cancelado = false
    carregar().then(() => {
      if (!cancelado) setPronto(true)
    })
    return () => {
      cancelado = true
    }
  }, [])

  return pronto
}
