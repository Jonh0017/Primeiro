import { formatarDuracao } from '../lib/format'

interface Props {
  duracaoTotal: number
  inicio: number
  fim: number
  onChange: (inicio: number, fim: number) => void
  onArrastar?: (segundos: number) => void // preview: move o player enquanto arrasta
  obterTempoAtualDoPlayer?: () => number
}

// Slider de dois cabos (dual-thumb range) feito com dois <input
// type="range"> nativos sobrepostos, em vez de uma lib de terceiros — o
// caso de uso é simples o bastante (dois valores numéricos com limites
// mútuos) pra não justificar mais uma dependência.
export function TimelineSelector({
  duracaoTotal,
  inicio,
  fim,
  onChange,
  onArrastar,
  obterTempoAtualDoPlayer,
}: Props) {
  const max = Math.max(1, Math.floor(duracaoTotal))

  function mudarInicio(valor: number) {
    const novoInicio = Math.min(valor, fim - 1)
    onChange(Math.max(0, novoInicio), fim)
    onArrastar?.(novoInicio)
  }

  function mudarFim(valor: number) {
    const novoFim = Math.max(valor, inicio + 1)
    onChange(inicio, Math.min(max, novoFim))
    onArrastar?.(novoFim)
  }

  const pctInicio = (inicio / max) * 100
  const pctFim = (fim / max) * 100

  return (
    <div className="w-full">
      <div className="relative h-8">
        <div className="absolute top-1/2 h-1.5 w-full -translate-y-1/2 rounded-full bg-neutral-200 dark:bg-neutral-800" />
        <div
          className="bg-brand-500 absolute top-1/2 h-1.5 -translate-y-1/2 rounded-full"
          style={{ left: `${pctInicio}%`, width: `${pctFim - pctInicio}%` }}
        />
        <input
          type="range"
          min={0}
          max={max}
          value={inicio}
          onChange={(e) => mudarInicio(Number(e.target.value))}
          className="range-thumb pointer-events-none absolute top-1/2 h-1.5 w-full -translate-y-1/2 appearance-none bg-transparent"
          aria-label="Início do corte"
        />
        <input
          type="range"
          min={0}
          max={max}
          value={fim}
          onChange={(e) => mudarFim(Number(e.target.value))}
          className="range-thumb pointer-events-none absolute top-1/2 h-1.5 w-full -translate-y-1/2 appearance-none bg-transparent"
          aria-label="Fim do corte"
        />
      </div>

      <div className="mt-2 flex items-center justify-between text-sm text-neutral-600 dark:text-neutral-400">
        <div className="flex items-center gap-2">
          <span>Início: {formatarDuracao(inicio)}</span>
          {obterTempoAtualDoPlayer && (
            <button
              type="button"
              onClick={() => mudarInicio(Math.floor(obterTempoAtualDoPlayer()))}
              className="text-brand-600 dark:text-brand-400 text-xs underline underline-offset-2"
            >
              usar posição atual
            </button>
          )}
        </div>
        <span className="font-medium text-neutral-900 dark:text-neutral-100">
          Duração: {formatarDuracao(fim - inicio)}
        </span>
        <div className="flex items-center gap-2">
          {obterTempoAtualDoPlayer && (
            <button
              type="button"
              onClick={() => mudarFim(Math.ceil(obterTempoAtualDoPlayer()))}
              className="text-brand-600 dark:text-brand-400 text-xs underline underline-offset-2"
            >
              usar posição atual
            </button>
          )}
          <span>Fim: {formatarDuracao(fim)}</span>
        </div>
      </div>
    </div>
  )
}
