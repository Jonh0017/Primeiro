import { useParams, Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { buscarCorte, urlDownload } from '../api/cortes'
import { useCorteStream } from '../hooks/useCorteStream'
import { StatusBadge } from '../components/StatusBadge'
import { ProgressBar } from '../components/ProgressBar'
import { formatarDuracao } from '../lib/format'

export function CorteDetalhePage() {
  const { id } = useParams<{ id: string }>()

  const { data: corteInicial } = useQuery({
    queryKey: ['corte', id],
    queryFn: () => buscarCorte(id!),
    enabled: !!id,
  })

  const { corte } = useCorteStream(id!, corteInicial)

  if (!corte) {
    return <div className="py-16 text-center text-neutral-500">Carregando…</div>
  }

  return (
    <div className="mx-auto max-w-2xl">
      <Link to="/cortes" className="text-brand-600 dark:text-brand-400 text-sm underline">
        ← Voltar ao histórico
      </Link>

      <div className="mt-4 flex items-center justify-between">
        <h1 className="truncate text-2xl font-semibold">{corte.titulo_original || 'Corte'}</h1>
        <StatusBadge status={corte.status} />
      </div>

      <p className="mt-1 text-sm text-neutral-500">
        {formatarDuracao(corte.inicio)} — {formatarDuracao(corte.fim)} · {corte.formato} ·{' '}
        {corte.plataforma}
      </p>

      {corte.thumbnail_url && (
        <img src={corte.thumbnail_url} alt="Thumbnail do corte" className="mt-4 w-full rounded-lg" />
      )}

      {(corte.status === 'pendente' || corte.status === 'processando') && (
        <div className="mt-6">
          <div className="mb-1 flex justify-between text-sm text-neutral-500">
            <span>{corte.status === 'pendente' ? 'Na fila…' : 'Processando…'}</span>
            <span>{corte.progresso}%</span>
          </div>
          <ProgressBar progresso={corte.progresso} />
        </div>
      )}

      {corte.status === 'erro' && (
        <p className="mt-6 rounded-md bg-red-50 p-3 text-sm text-red-700 dark:bg-red-500/10 dark:text-red-300">
          {corte.mensagem_erro || 'Ocorreu um erro ao processar este corte.'}
        </p>
      )}

      {corte.status === 'concluido' && (
        <div className="mt-6 flex gap-3">
          <a
            href={urlDownload(corte.id)}
            className="bg-brand-600 hover:bg-brand-700 inline-block rounded-md px-6 py-2 font-medium text-white"
          >
            Baixar vídeo
          </a>
          {corte.legenda_url && (
            <a
              href={corte.legenda_url}
              className="inline-block rounded-md border border-neutral-300 px-6 py-2 font-medium dark:border-neutral-700"
            >
              Baixar legenda (.srt)
            </a>
          )}
        </div>
      )}
    </div>
  )
}
