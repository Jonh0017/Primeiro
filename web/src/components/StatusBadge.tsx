import type { StatusCorte } from '../types/api'

const ESTILOS: Record<StatusCorte, string> = {
  pendente: 'bg-neutral-200 text-neutral-700 dark:bg-neutral-800 dark:text-neutral-300',
  processando: 'bg-brand-100 text-brand-700 dark:bg-brand-500/20 dark:text-brand-100',
  concluido: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-300',
  erro: 'bg-red-100 text-red-700 dark:bg-red-500/20 dark:text-red-300',
}

const ROTULOS: Record<StatusCorte, string> = {
  pendente: 'Pendente',
  processando: 'Processando',
  concluido: 'Concluído',
  erro: 'Erro',
}

export function StatusBadge({ status }: { status: StatusCorte }) {
  return (
    <span className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ${ESTILOS[status]}`}>
      {ROTULOS[status]}
    </span>
  )
}
