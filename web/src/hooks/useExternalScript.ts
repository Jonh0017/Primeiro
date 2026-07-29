import { useEffect, useState } from 'react'

// Cache module-level: se dois players montarem ao mesmo tempo (não deveria
// acontecer, já que só um é exibido por vez, mas é barato garantir), o
// script de embed correspondente (YouTube IFrame API / Twitch Embed) só é
// injetado uma vez no <head>.
const scriptsCarregados = new Map<string, Promise<void>>()

function carregarScript(src: string): Promise<void> {
  let promise = scriptsCarregados.get(src)
  if (!promise) {
    promise = new Promise((resolve, reject) => {
      const tag = document.createElement('script')
      tag.src = src
      tag.async = true
      tag.onload = () => resolve()
      tag.onerror = () => reject(new Error(`falha ao carregar script: ${src}`))
      document.head.appendChild(tag)
    })
    scriptsCarregados.set(src, promise)
  }
  return promise
}

export function useExternalScript(src: string): boolean {
  const [carregado, setCarregado] = useState(false)

  useEffect(() => {
    let cancelado = false
    carregarScript(src)
      .then(() => {
        if (!cancelado) setCarregado(true)
      })
      .catch(() => {
        if (!cancelado) setCarregado(false)
      })
    return () => {
      cancelado = true
    }
  }, [src])

  return carregado
}
