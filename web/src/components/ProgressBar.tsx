export function ProgressBar({ progresso }: { progresso: number }) {
  return (
    <div className="h-2 w-full overflow-hidden rounded-full bg-neutral-200 dark:bg-neutral-800">
      <div
        className="bg-brand-600 h-full rounded-full transition-all duration-300"
        style={{ width: `${Math.min(100, Math.max(0, progresso))}%` }}
      />
    </div>
  )
}
