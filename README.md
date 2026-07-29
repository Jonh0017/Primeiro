# Cortes de Live — Fase 1 (MVP)

Plataforma para gerar cortes de lives/VODs do YouTube e da Twitch. Este
repositório contém a **Fase 1**: API HTTP, worker assíncrono, pipeline
yt-dlp + ffmpeg (formato horizontal), fila via Redis/asynq, persistência em
PostgreSQL e storage de objetos via MinIO.

> Autenticação (JWT/OAuth), formatos vertical/quadrado com reenquadramento
> manual, legendas automáticas, marca d'água, cotas/rate limiting e o
> frontend React chegam nas Fases 2, 3 e 4 — ver [Roadmap](#roadmap).

## Sumário
- [Arquitetura e decisões técnicas](#arquitetura-e-decisões-técnicas)
- [Ambiente de execução escolhido](#ambiente-de-execução-escolhido)
- [Rodando nativo no Windows, sem Docker](#rodando-nativo-no-windows-sem-docker)
- [Rodando com Docker (quando disponível)](#rodando-com-docker-quando-disponível)
- [Variáveis de ambiente](#variáveis-de-ambiente)
- [Contrato da API](#contrato-da-api)
- [Testes](#testes)
- [Limitações conhecidas da Fase 1](#limitações-conhecidas-da-fase-1)
- [Avisos legais e de privacidade](#avisos-legais-e-de-privacidade)
- [Roadmap (Fases 2, 3, 4)](#roadmap)

## Arquitetura e decisões técnicas

```
Frontend → API Go (valida + enfileira) → Redis (asynq) → Worker Go →
  [yt-dlp --download-sections → ffmpeg → thumbnail → MinIO] → PostgreSQL (status)
```

A API **nunca** processa vídeo dentro do handler HTTP: ela valida a
requisição, consulta metadados (`yt-dlp --dump-json`, sem baixar mídia),
grava um job com status `pendente` e responde `202 Accepted` com um
`job_id`. Todo o trabalho pesado acontece no worker, consumido via fila.

Decisões e por quê:

| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| **Chi** para roteamento | Fiber | Fiber roda sobre `fasthttp`, não `net/http` — perde compatibilidade direta com boa parte do ecossistema padrão (SSE/WebSocket, `httptest`, middlewares genéricos). Chi é fino, idiomático e 100% `net/http`. |
| **pgx puro** (repositórios explícitos) em vez de **sqlc** | sqlc | sqlc exige um passo de geração de código (binário `sqlc` + `sqlc generate`) antes de compilar. Num ambiente de bootstrap sem Docker, isso é atrito extra sem ganho proporcional no tamanho atual do schema. Reavaliar se o número de queries crescer muito. |
| UUIDs gerados em **Go** (`google/uuid`), não `gen_random_uuid()` no Postgres | Extensão `pgcrypto`/`uuid-ossp` | Evita depender de `CREATE EXTENSION` (exige superuser), o que simplifica instalação nativa do Postgres no Windows. |
| **golang-migrate como biblioteca** (`cmd/migrate`) | CLI `migrate` standalone | Evita precisar baixar/colocar mais um binário no PATH manualmente; `go run ./cmd/migrate up` já funciona com o toolchain Go que o projeto já exige. |
| Shim `X-User-Id` + usuário "sistema" seedado | Implementar JWT já na Fase 1 | A Fase 1 do escopo pedido é só o pipeline de corte; a spec já separa autenticação para a Fase 2. O shim mantém o schema (FK `usuario_id`) correto desde já, sem bloquear o desenvolvimento. **Será removido na Fase 2.** |
| `url_video_final`/`url_thumbnail` guardam a **chave do objeto**, não uma URL assinada | Persistir a presigned URL | Presigned URLs expiram; persistir uma delas como se fosse permanente quebraria depois de alguns minutos. A API gera a URL assinada sob demanda em `GET /cortes/{id}/download`. |

## Ambiente de execução escolhido

Este projeto foi montado para **rodar nativamente no Windows, sem Docker**
(decisão tomada com o usuário na configuração inicial deste repositório).
Os artefatos Docker (`Dockerfile.api`, `Dockerfile.worker`,
`docker-compose.yml`) continuam presentes e funcionais — são a forma de
deploy prevista pela stack e o caminho recomendado para CI/produção — mas
o fluxo de desenvolvimento do dia a dia aqui é nativo.

## Rodando nativo no Windows, sem Docker

### 1. Pré-requisitos

| Dependência | Como obter no Windows |
|---|---|
| Go 1.22+ | `winget install GoLang.Go` (já detectado neste ambiente) |
| PostgreSQL 15+ | `winget install PostgreSQL.PostgreSQL.15` |
| Redis-compatível | O Redis oficial não suporta Windows nativamente. Use o [Memurai](https://www.memurai.com/) (drop-in compatível, tem edição gratuita) ou rode `redis-server` via WSL2. |
| MinIO | Baixe `minio.exe` em https://min.io/download e rode `minio.exe server C:\minio-data` |
| ffmpeg | `winget install Gyan.FFmpeg` |
| yt-dlp | `winget install yt-dlp.yt-dlp` |

Rode `.\scripts\check-deps.ps1` a qualquer momento para diagnosticar o que
falta (verifica binários no PATH e portas TCP das dependências).

### 2. Configurar

```powershell
Copy-Item .env.example .env
# Edite .env: usuário/senha do Postgres, credenciais do MinIO, etc.
```

### 3. Criar o banco e o bucket

```powershell
# Postgres: crie o banco "cortes_live" (psql, pgAdmin, ou):
psql -U postgres -c "CREATE DATABASE cortes_live;"

# Rode as migrations (cria tabelas usuarios/cortes/logs_processamento):
.\scripts\migrate.ps1 up

# MinIO: o bucket "cortes-live" é criado automaticamente no boot da API
# (ver internal/services/storage.go), não precisa criar manualmente.
```

### 4. Subir a API e o Worker (dois terminais)

```powershell
.\scripts\run-api.ps1      # terminal 1 — sobe em http://localhost:8080
.\scripts\run-worker.ps1   # terminal 2 — consome a fila
```

### 5. Testar o fluxo ponta a ponta

```powershell
# 1) Consultar metadados de um vídeo (sem baixar):
curl -X POST http://localhost:8080/videos/info `
  -H "Content-Type: application/json" `
  -d '{\"video_url\":\"https://www.youtube.com/watch?v=dQw4w9WgXcQ\"}'

# 2) Criar um corte:
curl -X POST http://localhost:8080/cortes `
  -H "Content-Type: application/json" `
  -d '{\"video_url\":\"https://www.youtube.com/watch?v=dQw4w9WgXcQ\",\"inicio\":10,\"fim\":25,\"formato\":\"horizontal\"}'
# -> 202 { "job_id": "...", "status": "pendente" }

# 3) Acompanhar o status (troque {id} pelo job_id acima):
curl http://localhost:8080/cortes/{id}

# 4) Quando status = "concluido", baixar:
curl -L http://localhost:8080/cortes/{id}/download -o corte.mp4
```

## Rodando com Docker (quando disponível)

```bash
docker compose up --build
```

Isso sobe `postgres`, `redis`, `minio`, roda as migrations (serviço
`migrate`, que termina sozinho) e então sobe `api` (porta 8080) e `worker`.
`docker compose down` para tudo; `docker compose down -v` também remove os
volumes (apaga dados do Postgres/MinIO).

## Variáveis de ambiente

Ver [.env.example](.env.example) — todas as variáveis estão comentadas lá.
Resumo das obrigatórias: `DATABASE_URL`, `MINIO_ACCESS_KEY`,
`MINIO_SECRET_KEY`. As demais têm defaults sensatos para desenvolvimento.

## Contrato da API

Formato de erro padrão em todos os endpoints:
```json
{ "erro": { "codigo": "url_invalida", "mensagem": "..." } }
```

### `POST /videos/info`
Consulta metadados sem baixar mídia.

- **Body**: `{ "video_url": "https://www.youtube.com/watch?v=..." }`
- **200**: `{ "titulo": "...", "duracao_segundos": 754, "plataforma": "youtube", "thumbnail_url": "https://..." }`
- **400** `url_invalida` — URL malformada ou esquema não http(s)
- **422** `plataforma_nao_suportada` / `video_indisponivel` — vídeo privado, removido ou plataforma fora de youtube/twitch

### `POST /cortes`
Cria um corte e enfileira o processamento. **Nunca bloqueia esperando o vídeo processar.**

- **Headers**: `Content-Type: application/json`. (Opcional, só Fase 1: `X-User-Id: <uuid>` — ver shim de usuário na tabela de decisões acima.)
- **Body**:
  ```json
  {
    "video_url": "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
    "inicio": 10,
    "fim": 25,
    "formato": "horizontal",
    "com_legenda": false,
    "com_marca_dagua": false
  }
  ```
- **202**: `{ "job_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6", "status": "pendente" }`
- **400** `corpo_invalido` — JSON malformado
- **422** `formato_invalido` / `intervalo_invalido` / `duracao_excede_limite` / `url_invalida` / `video_indisponivel` / `fim_alem_da_duracao` / `recurso_nao_disponivel` (legendas/marca d'água pedidas — só Fase 4)
- **409** `corte_duplicado` — já existe um corte idêntico ativo (mesmo usuário/vídeo/trecho/formato)

### `GET /cortes?status=&pagina=&por_pagina=`
Lista os cortes do usuário, paginado.

- **200**:
  ```json
  {
    "itens": [ { "id": "...", "status": "concluido", "progresso": 100, "download_url": "/cortes/.../download", "thumbnail_url": "https://...", "...": "..." } ],
    "pagina": 1, "por_pagina": 20, "total": 1
  }
  ```

### `GET /cortes/{id}`
Detalhe + status/progresso atual (para polling).

- **200**: mesmo formato de item da listagem acima.
- **400** `id_invalido` · **404** `corte_nao_encontrado`

### `GET /cortes/{id}/download`
- **302**: redireciona para uma URL assinada (válida por 15 min) do vídeo final.
- **404** `corte_nao_encontrado` · **409** `corte_nao_concluido`

### `DELETE /cortes/{id}`
Remove o corte e os arquivos associados no storage (best-effort).
- **204** sem corpo · **404** `corte_nao_encontrado`

### `GET /health`
- **200** `{ "status": "ok", "checks": { "database": "ok", "redis": "ok", "storage": "ok" } }`
- **503** quando `status` = `"degradado"` (algum check falhou)

### `GET /metrics`
Métricas Prometheus (`http_requests_total`, `http_request_duration_seconds`).

> `POST /auth/*`, OAuth, `GET /cortes/{id}/stream` (SSE) e as rotas
> protegidas por JWT ainda **não existem** nesta fase — chegam na Fase 2.
> Documentá-las agora seria descrever uma API que ainda não roda.

## Testes

```powershell
go test ./...                        # unitários (validações, parser de progresso do ffmpeg, config)
go test -tags=integration ./...      # + integração com testcontainers-go (exige Docker)
```

Os testes de integração (`internal/db/cortes_repo_integration_test.go`) só
compilam/rodam com a tag `integration` — não fazem parte do `go test ./...`
padrão porque exigem Docker, que está fora do fluxo nativo deste ambiente.
Um teste end-to-end automatizado contra yt-dlp/ffmpeg reais (baixando de
YouTube/Twitch de verdade) foi deliberadamente deixado de fora do CI: seria
lento, flaky e dependente de vídeos de terceiros permanecerem no ar — o
fluxo completo é validado manualmente (seção "Testar o fluxo ponta a
ponta" acima) e via os testes de integração do repositório + serviços.

## Limitações conhecidas da Fase 1

- Sem autenticação real (shim `X-User-Id`, ver tabela de decisões).
- Sem cotas/rate limiting por usuário (Fase 2).
- `com_legenda`/`com_marca_dagua` são recusados com `422` (Fase 4) em vez de silenciosamente ignorados.
- Formatos vertical/quadrado já fazem crop central automático; reenquadramento manual pelo usuário é Fase 3 (frontend).
- Sem limpeza automática de clipes expirados nem dead-letter queue explícita (asynq já faz retry com backoff; DLQ dedicado fica para a Fase 4).

## Avisos legais e de privacidade

- Cortar conteúdo de terceiros (lives/VODs de YouTube/Twitch) tem
  implicações de direitos autorais. Este software não concede nenhuma
  licença sobre o conteúdo processado — o usuário final é responsável por
  ter os direitos necessários sobre o que corta e publica. Recomenda-se
  adicionar termos de uso explícitos e, no futuro, restringir o uso a
  canais que o próprio usuário comprove administrar.
- Dados de usuário (quando a Fase 2 introduzir cadastro) devem seguir a
  LGPD: minimização de dados, base legal clara, e mecanismo de exclusão de
  conta/dados.

## Roadmap

- **Fase 2**: formatos vertical/quadrado com reenquadramento manual, thumbnail (já implementado nesta Fase 1), metadados de vídeo (já implementado), autenticação JWT + OAuth (Google/Twitch), cotas por plano, rate limiting, SSE de progresso.
- **Fase 3**: Frontend React + TypeScript + Vite (player, timeline de seleção visual, histórico, download).
- **Fase 4**: Legendas automáticas (Whisper), marca d'água, múltiplos workers, dashboards de métricas, limpeza automática de clipes expirados, planos/billing.
