import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { deletarCorte, listarCortes } from '../api/cortes'
import { StatusBadge } from '../components/StatusBadge'
import type { StatusCorte } from '../types/api'

const FILTROS: { valor: StatusCorte | undefined; rotulo: string }[] = [
  { valor: undefined, rotulo: 'Todos' },
  { valor: 'pendente', rotulo: 'Pendente' },
  { valor: 'processando', rotulo: 'Processando' },
  { valor: 'concluido', rotulo: 'Concluído' },
  { valor: 'erro', rotulo: 'Erro' },
]

export function HistoricoPage() {
  const [pagina, setPagina] = useState(1)
  const [statusFiltro, setStatusFiltro] = useState<StatusCorte | undefined>(undefined)
  const queryClient = useQueryClient()

  const { data, isLoading } = useQuery({
    queryKey: ['cortes', pagina, statusFiltro],
    queryFn: () => listarCortes(pagina, statusFiltro),
  })

  const deletar = useMutation({
    mutationFn: deletarCorte,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['cortes'] }),
  })

  const totalPaginas = data ? Math.max(1, Math.ceil(data.total / data.por_pagina)) : 1

  return (
    <div className="mx-auto max-w-3xl">
      <div className="mb-6 flex items-center justify-between">
        <h1 className="text-2xl font-semibold">Meus cortes</h1>
        <Link to="/" className="bg-brand-600 hover:bg-brand-700 rounded-md px-4 py-2 text-sm font-medium text-white">
          + Novo corte
        </Link>
      </div>

      <div className="mb-4 flex gap-2">
        {FILTROS.map((f) => (
          <button
            key={f.rotulo}
            onClick={() => {
              setStatusFiltro(f.valor)
              setPagina(1)
            }}
            className={`rounded-full px-3 py-1 text-sm ${
              statusFiltro === f.valor
                ? 'bg-neutral-900 text-white dark:bg-neutral-100 dark:text-neutral-900'
                : 'bg-neutral-100 text-neutral-600 dark:bg-neutral-800 dark:text-neutral-300'
            }`}
          >
            {f.rotulo}
          </button>
        ))}
      </div>

      {isLoading && <p className="text-neutral-500">Carregando…</p>}
      {data && data.itens.length === 0 && (
        <p className="text-neutral-500">Nenhum corte encontrado. Que tal criar o primeiro?</p>
      )}

      <ul className="flex flex-col gap-3">
        {data?.itens.map((corte) => (
          <li
            key={corte.id}
            className="flex items-center gap-4 rounded-lg border border-neutral-200 p-3 dark:border-neutral-800"
          >
            {corte.thumbnail_url ? (
              <img src={corte.thumbnail_url} alt="" className="h-16 w-28 shrink-0 rounded object-cover" />
            ) : (
              <div className="h-16 w-28 shrink-0 rounded bg-neutral-100 dark:bg-neutral-800" />
            )}

            <div className="min-w-0 flex-1">
              <Link to={`/cortes/${corte.id}`} className="truncate font-medium hover:underline">
                {corte.titulo_original || corte.video_url}
              </Link>
              <div className="mt-1 flex items-center gap-2 text-xs text-neutral-500">
                <StatusBadge status={corte.status} />
                <span>{corte.formato}</span>
                <span>{new Date(corte.criado_em).toLocaleString('pt-BR')}</span>
              </div>
            </div>

            <button
              onClick={() => deletar.mutate(corte.id)}
              disabled={deletar.isPending}
              className="shrink-0 text-sm text-red-600 hover:underline disabled:opacity-50 dark:text-red-400"
            >
              Remover
            </button>
          </li>
        ))}
      </ul>

      {totalPaginas > 1 && (
        <div className="mt-6 flex justify-center gap-2">
          <button
            disabled={pagina <= 1}
            onClick={() => setPagina((p) => p - 1)}
            className="rounded-md border border-neutral-300 px-3 py-1 text-sm disabled:opacity-40 dark:border-neutral-700"
          >
            Anterior
          </button>
          <span className="px-2 py-1 text-sm text-neutral-500">
            {pagina} / {totalPaginas}
          </span>
          <button
            disabled={pagina >= totalPaginas}
            onClick={() => setPagina((p) => p + 1)}
            className="rounded-md border border-neutral-300 px-3 py-1 text-sm disabled:opacity-40 dark:border-neutral-700"
          >
            Próxima
          </button>
        </div>
      )}
    </div>
  )
}
