import { useEffect, useState } from 'react'
import { urlStream } from '../api/cortes'
import type { Corte } from '../types/api'

// Consome GET /cortes/{id}/stream (SSE). O backend manda o estado atual
// assim que conecta e depois um evento a cada mudança real (via Postgres
// LISTEN/NOTIFY) — então este hook não faz polling, só escuta.
export function useCorteStream(id: string, estadoInicial?: Corte) {
  const [corte, setCorte] = useState<Corte | undefined>(estadoInicial)
  const [conectado, setConectado] = useState(false)

  useEffect(() => {
    const origem = new EventSource(urlStream(id))

    origem.addEventListener('open', () => setConectado(true))
    origem.addEventListener('status', (evento) => {
      try {
        setCorte(JSON.parse((evento as MessageEvent).data) as Corte)
      } catch {
        // evento malformado: ignora, o próximo evento/heartbeat corrige o estado
      }
    })
    origem.addEventListener('error', () => setConectado(false))

    return () => origem.close()
  }, [id])

  return { corte, conectado }
}
