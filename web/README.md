# Cortes de Live — Frontend (Fase 3)

React + TypeScript + Vite. Ver o [README da raiz do projeto](../README.md)
para arquitetura geral, como subir o backend e o contrato da API — este
arquivo cobre só o frontend.

## Stack

- **React 19 + TypeScript + Vite** (pedido pela spec)
- **Tailwind CSS v4** para estilo — utilitário, sem mais uma camada de
  componentes pra manter em sincronia com o design.
- **TanStack Query** para estado de servidor (listagem/detalhe de cortes,
  mutações) — cache, retry e invalidação sem reinventar isso na mão.
- **react-router-dom** para as rotas.
- **fetch nativo** (sem axios) num client fino em `src/api/client.ts`, com
  renovação automática do access token via refresh token em caso de 401.

## Rodando

```powershell
cd web
npm install
npm run dev      # http://localhost:5173, com proxy de /api -> localhost:8080 (ver vite.config.ts)
```

Precisa da API rodando em `http://localhost:8080` (ver README da raiz).

## Autenticação no frontend

- `access_token` fica só em memória (nunca em localStorage) — some ao
  recarregar a página, e por isso todo boot da aplicação tenta renovar
  a sessão via `refresh_token` primeiro (ver `AuthContext`).
- `refresh_token` fica em `localStorage` (precisa sobreviver a reloads).
  É rotativo: cada uso invalida o anterior.
- Login social (Google/Twitch): o backend redireciona para
  `/oauth/callback#data=...` com os tokens no *fragmento* da URL (nunca
  enviado ao servidor, não aparece em log de acesso) — `OAuthCallbackPage`
  lê o fragmento, aplica os tokens e limpa a URL.
- `GET /cortes/{id}/stream` (SSE) e `GET /cortes/{id}/download` recebem o
  token via `?access_token=` em vez do header `Authorization`, porque
  `EventSource` e navegação direta do navegador (`<a href>`) não permitem
  mandar headers customizados — o backend aceita esse fallback só nessas
  duas rotas (ver `internal/middleware/jwtauth.go`).

## Preview do vídeo / seleção de trecho

`NovoCortePage` usa o player oficial embutido de cada plataforma (YouTube
IFrame API ou Twitch Player embed — carregados dinamicamente, ver
`hooks/useYouTubeIframeApi.ts` e `components/players/TwitchPlayer.tsx`)
com uma `TimelineSelector` (slider de dois cabos) sobreposta para marcar
início/fim, incluindo um atalho "usar posição atual" que lê o tempo
corrente do player.

## Limitações conhecidas desta fase

- Sem testes automatizados de frontend (Vitest/Testing Library) — fora do
  escopo desta rodada; a spec original também não pediu explicitamente.
- Legendas automáticas e marca d'água não aparecem no formulário porque o
  backend ainda não as implementa (Fase 4) — evita oferecer uma opção que
  sempre falharia.
