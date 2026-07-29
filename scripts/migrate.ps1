param(
    [Parameter(Mandatory = $true)]
    [ValidateSet("up", "down", "version")]
    [string]$Comando
)

# Aplica/reverte as migrations do Postgres (equivalente a `make migrate-up`
# / `make migrate-down`). Uso:
#   .\scripts\migrate.ps1 up
#   .\scripts\migrate.ps1 down
#   .\scripts\migrate.ps1 version
go run ./cmd/migrate $Comando
