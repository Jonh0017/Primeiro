# Verifica se as dependencias nativas (sem Docker) estao disponiveis:
# binarios no PATH (go, ffmpeg, yt-dlp) e portas TCP das dependencias de
# infraestrutura (Postgres, Redis, MinIO). Nao instala nada sozinho -
# so diagnostica e sugere o comando de instalacao.
#
# Uso: .\scripts\check-deps.ps1

function Test-Binario {
    param([string]$Nome, [string]$SugestaoInstalacao)
    $cmd = Get-Command $Nome -ErrorAction SilentlyContinue
    if ($cmd) {
        Write-Host "[OK] $Nome encontrado em $($cmd.Source)" -ForegroundColor Green
    } else {
        Write-Host "[FALTANDO] $Nome nao esta no PATH. Instale com: $SugestaoInstalacao" -ForegroundColor Yellow
    }
}

function Test-Porta {
    param([string]$Servico, [string]$HostName, [int]$Porta, [string]$SugestaoInstalacao)
    $resultado = Test-NetConnection -ComputerName $HostName -Port $Porta -WarningAction SilentlyContinue
    if ($resultado.TcpTestSucceeded) {
        Write-Host "[OK] $Servico respondendo em $HostName`:$Porta" -ForegroundColor Green
    } else {
        Write-Host "[FALTANDO] $Servico nao respondeu em $HostName`:$Porta. $SugestaoInstalacao" -ForegroundColor Yellow
    }
}

Write-Host "== Binarios (PATH) ==" -ForegroundColor Cyan
Test-Binario -Nome "go"      -SugestaoInstalacao "winget install GoLang.Go"
Test-Binario -Nome "node"    -SugestaoInstalacao "winget install OpenJS.NodeJS.LTS (so precisa p/ rodar o frontend em web/)"
Test-Binario -Nome "ffmpeg"  -SugestaoInstalacao "winget install Gyan.FFmpeg"
Test-Binario -Nome "yt-dlp"  -SugestaoInstalacao "winget install yt-dlp.yt-dlp"
Test-Binario -Nome "whisper-cli" -SugestaoInstalacao "opcional, so p/ legendas automaticas: https://github.com/ggml-org/whisper.cpp"

Write-Host ""
Write-Host "== Infraestrutura (portas TCP) ==" -ForegroundColor Cyan
Test-Porta -Servico "PostgreSQL" -HostName "localhost" -Porta 5432 -SugestaoInstalacao "winget install PostgreSQL.PostgreSQL.15 (ou rode via Docker)"
Test-Porta -Servico "Redis"      -HostName "localhost" -Porta 6379 -SugestaoInstalacao "Instale o Memurai (https://www.memurai.com/) ou rode Redis via WSL2"
Test-Porta -Servico "MinIO"      -HostName "localhost" -Porta 9000 -SugestaoInstalacao "Baixe minio.exe em https://min.io/download e rode: minio.exe server C:\minio-data"

Write-Host ""
Write-Host "Consulte o README.md (secao 'Rodando nativo no Windows, sem Docker') para o passo a passo completo de cada item." -ForegroundColor Cyan
