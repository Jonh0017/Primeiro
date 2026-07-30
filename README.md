# Cortes de Live — Fases 1, 2, 3 e 4

Plataforma para gerar cortes de lives/VODs do YouTube e da Twitch. Este
repositório contém as **quatro fases do escopo original**: API HTTP,
worker assíncrono, pipeline yt-dlp + ffmpeg, fila via Redis/asynq,
persistência em PostgreSQL, storage de objetos via MinIO, autenticação
JWT + OAuth (Google/Twitch), cotas por plano, rate limiting, progresso em
tempo real via SSE, frontend React + TypeScript + Vite completo, legendas
automáticas (whisper.cpp), marca d'água, suporte a múltiplos workers,
métricas Prometheus do pipeline, limpeza periódica automática e a
infraestrutura de planos (sem gateway de pagamento real — ver
[Limitações conhecidas](#limitações-conhecidas)).

## Sumário
- [Arquitetura e decisões técnicas](#arquitetura-e-decisões-técnicas)
- [Ambiente de execução escolhido](#ambiente-de-execução-escolhido)
- [Rodando nativo no Windows, sem Docker](#rodando-nativo-no-windows-sem-docker)
- [Rodando com Docker (quando disponível)](#rodando-com-docker-quando-disponível)
- [Variáveis de ambiente](#variáveis-de-ambiente)
- [Contrato da API](#contrato-da-api)
- [Testes](#testes)
- [Limitações conhecidas](#limitações-conhecidas)
- [Avisos legais e de privacidade](#avisos-legais-e-de-privacidade)
- [Roadmap (além do escopo original)](#roadmap)

## Arquitetura e decisões técnicas

```
Frontend → API Go (autentica + valida + enfileira) → Redis (asynq) → Worker Go →
  [yt-dlp --download-sections → ffmpeg → thumbnail → MinIO] → PostgreSQL (status)
                                                                     │
                                                    trigger pg_notify (UPDATE em cortes)
                                                                     ▼
                                          API Go (LISTEN) → SSE → Frontend (tempo real)
```

A API **nunca** processa vídeo dentro do handler HTTP: ela autentica,
valida a requisição, consulta metadados (`yt-dlp --dump-json`, sem baixar
mídia), grava um job com status `pendente` e responde `202 Accepted` com
um `job_id`. Todo o trabalho pesado acontece no worker, consumido via fila.

Decisões e por quê:

| Decisão | Alternativa considerada | Motivo |
|---|---|---|
| **Chi** para roteamento | Fiber | Fiber roda sobre `fasthttp`, não `net/http` — perde compatibilidade direta com boa parte do ecossistema padrão (SSE, `httptest`, middlewares genéricos). SSE em particular depende de `http.Flusher` do `net/http`. |
| **pgx puro** (repositórios explícitos) em vez de **sqlc** | sqlc | sqlc exige um passo de geração de código antes de compilar — atrito extra sem ganho proporcional no tamanho atual do schema. |
| UUIDs gerados em **Go**, não `gen_random_uuid()` no Postgres | Extensão `pgcrypto` | Evita `CREATE EXTENSION` (exige superuser), simplificando instalação nativa do Postgres no Windows. |
| **golang-migrate como biblioteca** (`cmd/migrate`) | CLI `migrate` standalone | Evita mais um binário manual no PATH; `go run ./cmd/migrate up` já funciona com o toolchain Go. |
| **bcrypt** para hash de senha | argon2id | bcrypt tem um único parâmetro de custo e é mais simples de usar corretamente; argon2id só compensa a complexidade extra em cenários de ataque com GPU em escala maior que a de um MVP. |
| **JWT HS256** (segredo simétrico) | RS256 | Um único serviço emite e valida os tokens — chave pública do RS256 não traz benefício aqui, só complexidade de rotação. Reavaliar se outro serviço precisar validar tokens sem conhecer o segredo. |
| **Refresh token opaco** (aleatório, hash SHA-256 no banco) | Refresh token também em JWT | Revogação/rotação viram um `UPDATE` simples no banco; JWT de refresh exigiria uma blocklist para ter o mesmo efeito. Consequência direta: logout e "um refresh token só pode ser usado uma vez" funcionam sem infraestrutura extra. |
| **SSE via Postgres LISTEN/NOTIFY** (trigger `AFTER UPDATE` em `cortes`) | Polling da API no banco | Qualquer `UPDATE` em `cortes` — do worker, de um script administrativo, do que for — dispara a notificação automaticamente. O handler HTTP só dá `LISTEN` e filtra pelo id; o worker não sabe nada sobre SSE. |
| **Rate limit no Redis** (contador por hora, por usuário) | Rate limit em memória do processo | A API pode rodar em múltiplas réplicas atrás de um load balancer; um contador em memória local seria furado trivialmente (cada réplica conta do zero). |
| `url_video_final`/`url_thumbnail` guardam a **chave do objeto**, não uma URL assinada | Persistir a presigned URL | Presigned URLs expiram; a API gera a URL assinada sob demanda em `GET /cortes/{id}/download`. |
| **Tailwind CSS** no frontend | Component library (MUI/Chakra) | Utilitário, sem uma segunda camada de componentes pra manter em sincronia com o design; suficiente pro tamanho atual da UI. |
| **TanStack Query** para estado de servidor | Redux/Context manual | Cache, retry e invalidação de queries "de graça" — o estado que realmente precisa de gerência manual (sessão) já fica isolado no `AuthContext`. |
| `fetch` nativo em vez de axios | axios | Um wrapper fino (`api/client.ts`) com refresh automático de token no 401 cobre o que era necessário sem mais uma dependência. |
| Access token só em memória; refresh token em `localStorage` | Ambos em localStorage / cookies httpOnly | Meio-termo pragmático: refresh token em cookie httpOnly seria mais resistente a XSS, mas exigiria o backend emitir `Set-Cookie` em vez de JSON — mudança maior, deixada como hardening futuro (ver README do frontend). |
| Token do SSE/download via `?access_token=` (só nessas 2 rotas) | Exigir header em tudo | `EventSource` e navegação direta (`<a href>`) não permitem headers customizados — é a limitação da plataforma, não uma escolha de design; por isso o fallback é opt-in por rota, não global (ver `internal/middleware/jwtauth.go`). |
| Player embutido real (YouTube IFrame API / Twitch Embed) para o preview | Slider numérico sem embed | Mais fiel ao produto final ("seleciona visualmente o trecho"), ao custo de integrar duas APIs de embed diferentes — decisão tomada com o usuário. |
| Tokens do OAuth no **fragmento** da URL de redirect (`#data=...`) | Query string | Fragmentos não são enviados ao servidor nem aparecem em log de acesso/proxy — só o JS já carregado no navegador consegue ler via `window.location.hash`. |
| **whisper.cpp como binário externo** (os/exec, mesmo padrão de ffmpeg/yt-dlp) | API paga (OpenAI Whisper API) | Não amarra o projeto a uma conta/cobrança por minuto transcrito; roda 100% local, consistente com o resto do pipeline. Custo: usuário precisa instalar o binário + baixar um modelo (ver `.env.example`). |
| Legenda em **segunda passada de encode** (transcreve o clipe já cortado, depois queima) | Transcrever o vídeo original antes de cortar | Os timestamps do `.srt` precisam ser relativos ao clipe final, não ao vídeo original — só dá pra gerar depois que o corte existe. |
| Marca d'água aplicada na **mesma passada** do crop (`filter_complex` com overlay) | Passada separada, como a legenda | Overlay não depende de nenhum processamento posterior (diferente da legenda, que depende da transcrição) — combinar tudo num único encode evita gravar/ler o arquivo intermediário à toa. |
| **Sem gateway de pagamento real** em `/billing` | Integrar Stripe/Mercado Pago | Exigiria credenciais reais e testes ponta a ponta que não são possíveis neste ambiente — decisão tomada explicitamente com o usuário. O endpoint troca `plano`/`cota_mensal` direto, como um webhook de pagamento confirmado faria depois. |
| **Múltiplos workers via réplicas de processo**, não sharding manual | Particionar a fila por worker | asynq já distribui as tasks do Redis entre quantos processos estiverem consumindo — escalar é só rodar mais um `cmd/worker` (localmente, `docker compose up --scale worker=N`, ou `replicas` no k8s), sem nenhuma mudança de código. |
| Limpeza periódica como **goroutine com ticker dentro do próprio worker** | Cron job / processo separado | Menos uma peça de infraestrutura pra operar (não precisa de um `cron` do SO nem de um `CronJob` do k8s à parte) — o worker já é o processo de longa duração natural para isso. Reavaliar se a limpeza precisar de uma cadência muito diferente da razoável para um worker (ex.: uma vez por semana num horário fixo). |

> Nota sobre "múltiplos workers": a arquitetura já suportava isso desde a
> Fase 1 (é uma fila Redis clássica, sem estado compartilhado entre
> consumidores) — o que a Fase 4 adiciona de fato é a documentação/prática
> disso (`docker compose --scale`, manifests k8s com `replicas: 3`) e as
> métricas Prometheus para observar o pipeline através de várias réplicas.

## Ambiente de execução escolhido

Este projeto foi montado para **rodar nativamente no Windows, sem Docker**
(decisão tomada com o usuário). Os artefatos Docker (`Dockerfile.api`,
`Dockerfile.worker`, `docker-compose.yml`) continuam presentes e
funcionais — são o caminho recomendado para CI/produção — mas o fluxo de
desenvolvimento do dia a dia aqui é nativo.

## Rodando nativo no Windows, sem Docker

### 1. Pré-requisitos

| Dependência | Como obter no Windows |
|---|---|
| Go 1.22+ | `winget install GoLang.Go` |
| Node.js 20+ (frontend) | `winget install OpenJS.NodeJS.LTS` |
| Git | `winget install Git.Git` |
| PostgreSQL 15+ | `winget install PostgreSQL.PostgreSQL.15` |
| Redis-compatível | [Memurai](https://www.memurai.com/) (drop-in, tem edição gratuita) ou Redis via WSL2 |
| MinIO | Baixe `minio.exe` em https://min.io/download e rode `minio.exe server C:\minio-data` |
| ffmpeg | `winget install Gyan.FFmpeg` |
| yt-dlp | `winget install yt-dlp.yt-dlp` |
| whisper.cpp (opcional, só p/ legendas) | Baixe/compile em https://github.com/ggml-org/whisper.cpp e um modelo (ex.: `ggml-base.bin`) |

Rode `.\scripts\check-deps.ps1` a qualquer momento para diagnosticar o que
falta. whisper.cpp e a marca d'água (um PNG seu) são opcionais — sem
`WHISPER_MODEL_PATH`/`WATERMARK_PATH` configurados no `.env`,
`com_legenda`/`com_marca_dagua` são recusados com `422` na criação do
corte em vez de deixar o job falhar depois no worker.

### 2. Configurar

```powershell
Copy-Item .env.example .env
# Gere segredos fortes para JWT_SECRET e JWT_REFRESH_SECRET, por exemplo:
#   [Convert]::ToBase64String((1..32 | ForEach-Object { Get-Random -Max 256 }))
# Edite .env com esses valores + credenciais do Postgres/MinIO.
```

OAuth (Google/Twitch) é opcional — sem `GOOGLE_OAUTH_ID`/`TWITCH_OAUTH_ID`
preenchidos, `GET /auth/oauth/google` e `/twitch` respondem `503` em vez de
impedir a API de subir. Para testar de verdade, cadastre um app em
https://console.cloud.google.com/apis/credentials e/ou
https://dev.twitch.tv/console/apps, com Redirect URI =
`http://localhost:8080/auth/callback`.

### 3. Criar o banco e o bucket

```powershell
psql -U postgres -c "CREATE DATABASE cortes_live;"
.\scripts\migrate.ps1 up
# O bucket "cortes-live" é criado automaticamente no boot da API.
```

### 4. Subir a API e o Worker (dois terminais)

```powershell
.\scripts\run-api.ps1      # http://localhost:8080
.\scripts\run-worker.ps1
```

### 5. Subir o frontend (terceiro terminal)

```powershell
cd web
npm install
npm run dev      # http://localhost:5173
```

Abra `http://localhost:5173`, crie uma conta (ou entre com Google/Twitch,
se configurado), cole a URL de um vídeo, selecione o trecho no player,
escolha o formato e crie o corte — o progresso aparece em tempo real
(SSE) na página do corte. Detalhes do frontend em [web/README.md](web/README.md).

### 6. Ou testar só a API via curl, sem o frontend

```powershell
# 1) Criar conta:
curl -X POST http://localhost:8080/auth/registrar `
  -H "Content-Type: application/json" `
  -d '{\"email\":\"voce@exemplo.com\",\"senha\":\"senha12345\",\"nome\":\"Seu Nome\"}'
# -> 201 { "usuario": {...}, "access_token": "...", "refresh_token": "..." }
# Guarde o access_token — vamos chamar de $TOKEN abaixo.

# 2) Criar um corte (rota protegida por JWT):
curl -X POST http://localhost:8080/cortes `
  -H "Content-Type: application/json" `
  -H "Authorization: Bearer $TOKEN" `
  -d '{\"video_url\":\"https://www.youtube.com/watch?v=dQw4w9WgXcQ\",\"inicio\":10,\"fim\":25,\"formato\":\"horizontal\"}'
# -> 202 { "job_id": "...", "status": "pendente" }

# 3a) Acompanhar via polling:
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/cortes/{id}

# 3b) OU acompanhar em tempo real via SSE:
curl -N -H "Authorization: Bearer $TOKEN" http://localhost:8080/cortes/{id}/stream

# 4) Quando status = "concluido", baixar:
curl -L -H "Authorization: Bearer $TOKEN" http://localhost:8080/cortes/{id}/download -o corte.mp4
```

## Rodando com Docker (quando disponível)

```bash
docker compose up --build
```

Sobe `postgres`, `redis`, `minio`, roda as migrations (serviço `migrate`,
que termina sozinho) e então `api` (porta 8080) e `worker` (métricas em
`:9090/metrics`). Lembre-se de trocar os valores de exemplo de
`JWT_SECRET`/`JWT_REFRESH_SECRET` no `docker-compose.yml` por segredos
reais antes de subir em qualquer ambiente compartilhado — os valores
comentados no arquivo são só para dev local.

Para rodar múltiplos workers em paralelo (Fase 4 — "múltiplos workers"):

```bash
docker compose up --build --scale worker=3
```

O asynq distribui as tasks do Redis entre as 3 réplicas automaticamente,
sem nenhuma configuração extra. Para Kubernetes, ver
[deployments/](deployments/) (manifests de referência com
`worker-deployment.yaml` já configurado com `replicas: 3`).

Legendas automáticas e marca d'água **não vêm habilitadas** na imagem
Docker padrão do worker (exigiriam empacotar whisper.cpp + um modelo de
alguns GB, ou um PNG específico da sua marca, na imagem genérica) — monte
os arquivos via volume e configure `WHISPER_PATH`/`WHISPER_MODEL_PATH`/
`WATERMARK_PATH` no serviço `worker` do `docker-compose.yml` (comentado
lá com um exemplo) se forem usadas.

## Variáveis de ambiente

Ver [.env.example](.env.example) — todas comentadas lá. Obrigatórias:
`DATABASE_URL`, `MINIO_ACCESS_KEY`, `MINIO_SECRET_KEY`, `JWT_SECRET`,
`JWT_REFRESH_SECRET`. As demais têm defaults sensatos para desenvolvimento.

## Contrato da API

Formato de erro padrão em todos os endpoints:
```json
{ "erro": { "codigo": "url_invalida", "mensagem": "..." } }
```
Rotas protegidas exigem `Authorization: Bearer <access_token>`.

### Autenticação

#### `POST /auth/registrar`
- **Body**: `{ "email": "...", "senha": "min. 8 caracteres", "nome": "..." }`
- **201**: `{ "usuario": {"id","email","nome","plano"}, "access_token", "refresh_token" }`
- **422** `email_invalido` / `senha_fraca` / `nome_obrigatorio` · **409** `email_ja_cadastrado`

#### `POST /auth/login`
- **Body**: `{ "email": "...", "senha": "..." }`
- **200**: mesmo formato do registrar · **401** `credenciais_invalidas`

#### `POST /auth/refresh`
- **Body**: `{ "refresh_token": "..." }` — rotativo: o token usado é revogado e um novo par é emitido.
- **200**: novo par de tokens · **401** `refresh_token_invalido`

#### `POST /auth/logout`
- **Body**: `{ "refresh_token": "..." }` — **204** (idempotente)

#### `GET /auth/oauth/google` · `GET /auth/oauth/twitch`
- **302** redireciona para a tela de consentimento do provedor
- **503** `oauth_nao_configurado` se as credenciais não estiverem no `.env`

#### `GET /auth/callback?code=&state=`
Callback único para os dois provedores (o `state` assinado carrega qual deles).
- **302**: redireciona para `{FRONTEND_URL}/oauth/callback#data=<tokens em JSON>` — o frontend lê o fragmento e completa o login (ver `web/src/pages/OAuthCallbackPage.tsx`)
- **400** `code_ausente` / `state_invalido` / `provider_desconhecido` · **422** `oauth_falhou`

### Vídeos e cortes

#### `POST /videos/info`
- **Body**: `{ "video_url": "..." }`
- **200**: `{ "titulo", "duracao_segundos", "plataforma", "thumbnail_url" }`
- **400** `url_invalida` · **422** `plataforma_nao_suportada` / `video_indisponivel`

#### `POST /cortes` 🔒
- **Body**:
  ```json
  { "video_url": "https://www.youtube.com/watch?v=dQw4w9WgXcQ", "inicio": 10, "fim": 25, "formato": "horizontal", "com_legenda": false, "com_marca_dagua": false }
  ```
- **202**: `{ "job_id", "status": "pendente" }`
- **400** `corpo_invalido` · **403** `cota_excedida` · **409** `corte_duplicado` · **429** `limite_de_cortes_excedido`
- **422** `formato_invalido` / `intervalo_invalido` / `duracao_excede_limite` / `url_invalida` / `video_indisponivel` / `fim_alem_da_duracao` / `legendas_nao_configuradas` (falta `WHISPER_MODEL_PATH` no ambiente) / `marca_dagua_nao_configurada` (falta `WATERMARK_PATH`)

#### `GET /cortes?status=&pagina=&por_pagina=` 🔒
- **200**: `{ "itens": [...], "pagina", "por_pagina", "total" }`. Cada item traz `thumbnail_url` e, quando `com_legenda=true` e o corte está `concluido`, `legenda_url` (URL assinada do `.srt`, 15 min) — ambos ausentes (`omitempty`) até lá.

#### `GET /cortes/{id}` 🔒
- **200**: item com `status`/`progresso` atuais · **404** `corte_nao_encontrado`

#### `GET /cortes/{id}/stream` 🔒
Server-Sent Events. Envia o estado atual imediatamente e depois um evento
`status` a cada mudança (via Postgres `LISTEN`/`NOTIFY`), até `concluido`
ou `erro`. Heartbeat (`: heartbeat`) a cada 20s para atravessar proxies.
Aceita o token via `?access_token=` além do header (`EventSource` não
manda headers customizados).

#### `GET /cortes/{id}/download` 🔒
- **302** redireciona para URL assinada (15 min) · **404** / **409** `corte_nao_concluido`
- Também aceita `?access_token=` (o frontend usa um `<a href>` normal em vez de fetch, pra não lidar com CORS ao seguir o redirect)

#### `DELETE /cortes/{id}` 🔒
- **204** · **404** `corte_nao_encontrado`

### Billing (infraestrutura de plano, sem gateway de pagamento — ver [Limitações conhecidas](#limitações-conhecidas))

#### `GET /billing/plano` 🔒
- **200**: `{ "plano": "free"|"pro", "cota_mensal", "cota_usada" }`

#### `POST /billing/upgrade` 🔒
- **Body**: `{ "plano": "pro" }`
- **200**: `{ "plano", "cota_mensal" }` · **422** `plano_invalido`

### Operacional

#### `GET /health`
`{ "status": "ok"|"degradado", "checks": {"database","redis","storage"} }` — **200** ou **503**

#### `GET /metrics` (API, porta `PORT`)
Métricas Prometheus HTTP (`http_requests_total`, `http_request_duration_seconds`).

#### `GET /metrics` (worker, porta `WORKER_METRICS_PORT`, padrão `9090`)
Métricas do pipeline: `cortes_processados_total{status}`,
`corte_processamento_duracao_segundos`,
`corte_etapa_duracao_segundos{etapa="download"|"encode"|"legenda"|"upload"}`.
Processo HTTP separado do da API — rode `curl http://localhost:9090/metrics`
com o worker de pé para conferir.

## Testes

```powershell
go test ./...                        # unitários (auth, validações, parser de progresso do ffmpeg, config)
go test -tags=integration ./...      # + integração com testcontainers-go (exige Docker)
```

Cobertura da Fase 2: hash/verificação de senha (bcrypt), geração e
validação de JWT (incluindo expiração e segredo incorreto), assinatura e
verificação do `state` do OAuth (incluindo adulteração). Um teste
automatizado do fluxo OAuth completo (troca de código real com
Google/Twitch) não faz sentido em CI — exigiria credenciais reais e um
navegador; a interface `auth.Provider` existe justamente para permitir
mocká-la em testes de handler no futuro, se necessário.

Cobertura da Fase 4: escape de caminho para o filtro `subtitles` do ffmpeg
(o caso que mais quebra silenciosamente — letra de unidade do Windows
colidindo com o separador do filtro), posicionamento do overlay da marca
d'água, e testes de integração (`-tags=integration`) para
`ResetarCotasVencidas`/`ListarExpirados`/`DeletarComoSistema`/`AtualizarPlano`
contra um Postgres real. Não há teste automatizado de uma transcrição real
via whisper.cpp — exigiria o binário + um modelo de vários MB disponíveis
no ambiente de CI, então a integração é validada manualmente (a mesma
lógica de "documentar em vez de instalar automaticamente" usada para
ffmpeg/yt-dlp/Postgres neste projeto).

## Limitações conhecidas

- Incremento de cota (`cota_usada`) não é atômico com a criação do corte (duas escritas separadas) — ver comentário em `internal/handlers/cortes.go`.
- **Billing sem gateway de pagamento real**: `POST /billing/upgrade` troca o plano direto, sem Stripe/Mercado Pago/etc. — decisão tomada explicitamente com o usuário (não há como testar uma integração de pagamento ponta a ponta neste ambiente). É o ponto de entrada pronto pra plugar um gateway de verdade depois (ver comentário em `internal/handlers/billing.go`); até lá, não use isso para cobrar ninguém de verdade.
- Legendas automáticas dependem de whisper.cpp instalado separadamente (não empacotado na imagem Docker padrão do worker) — sem `WHISPER_MODEL_PATH`, `com_legenda=true` é recusado com `422`, não falha silenciosamente.
- O progresso (SSE/polling) "reinicia" visualmente de 0% a 100% durante o burn-in da legenda, depois de já ter chegado a 100% no encode principal — são duas passadas de ffmpeg reportando progresso cada uma da própria passada, não uma única barra ponderada entre as duas.
- Sem "logout de todos os dispositivos" (só revoga o refresh token informado).
- Frontend sem testes automatizados (Vitest/Testing Library) — ver `web/README.md`.
- Reenquadramento manual do crop vertical/quadrado (mover o foco do corte) ainda não existe no frontend — o crop é sempre centralizado (aplicado no worker, ver `internal/services/ffmpeg.go`).
- Manifests em `deployments/` não foram testados contra um cluster Kubernetes real (nenhum disponível neste ambiente) — ver `deployments/README.md`.

## Avisos legais e de privacidade

- Cortar conteúdo de terceiros (lives/VODs de YouTube/Twitch) tem
  implicações de direitos autorais. Este software não concede nenhuma
  licença sobre o conteúdo processado — o usuário final é responsável por
  ter os direitos necessários. Recomenda-se termos de uso explícitos e, no
  futuro, restringir o uso a canais que o próprio usuário comprove administrar.
- Dados de usuário (email, senha com hash, tokens) já existem a partir
  desta fase — siga a LGPD: minimização de dados, base legal clara para o
  tratamento, e um mecanismo de exclusão de conta/dados (ainda não
  implementado; ver Roadmap).

## Roadmap

As quatro fases do escopo original estão implementadas. O que ficou de
fora, listado nas [Limitações conhecidas](#limitações-conhecidas) acima,
como próximos passos honestos (não fingir que estão prontos):

- Integração real de pagamento (Stripe/Mercado Pago) por trás de `/billing`.
- Reenquadramento manual do crop (vertical/quadrado) no frontend — hoje sempre centralizado.
- Exclusão de conta/dados (LGPD) — hoje não há endpoint para isso.
- Testes automatizados de frontend (Vitest/Testing Library).
- Progresso ponderado entre as duas passadas de encode quando há legenda (hoje reinicia visualmente na segunda passada).
- Validar os manifests de `deployments/` contra um cluster Kubernetes real.
