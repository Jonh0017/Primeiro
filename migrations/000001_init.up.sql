-- Fase 1: schema inicial (usuarios, cortes, logs_processamento).
--
-- Decisão: os UUIDs são gerados em Go (google/uuid) em vez de
-- gen_random_uuid()/uuid_generate_v4() no Postgres. Isso evita depender das
-- extensões pgcrypto/uuid-ossp, o que simplifica instalação nativa (sem
-- Docker) no Windows — só precisa do Postgres "puro", sem passo extra de
-- CREATE EXTENSION exigindo superuser.

CREATE TABLE usuarios (
    id               UUID PRIMARY KEY,
    email            TEXT NOT NULL UNIQUE,
    senha_hash       TEXT,
    nome             TEXT NOT NULL,
    provedor_oauth   TEXT,
    avatar_url       TEXT,
    plano            TEXT NOT NULL DEFAULT 'free' CHECK (plano IN ('free', 'pro')),
    cota_mensal      INTEGER NOT NULL DEFAULT 20,
    cota_usada       INTEGER NOT NULL DEFAULT 0,
    criado_em        TIMESTAMPTZ NOT NULL DEFAULT now(),
    atualizado_em    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Usuário "sistema" usado pela API enquanto a autenticação (Fase 2) não
-- existe. Todo corte criado sem JWT fica associado a ele.
INSERT INTO usuarios (id, email, nome, plano, cota_mensal)
VALUES ('00000000-0000-0000-0000-000000000001', 'sistema@cortes-live.local', 'Usuário Sistema (MVP)', 'pro', 999999);

CREATE TABLE cortes (
    id                       UUID PRIMARY KEY,
    usuario_id               UUID NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
    video_url                TEXT NOT NULL,
    plataforma               TEXT NOT NULL CHECK (plataforma IN ('youtube', 'twitch')),
    titulo_original          TEXT NOT NULL DEFAULT '',
    inicio_segundos          INTEGER NOT NULL CHECK (inicio_segundos >= 0),
    fim_segundos             INTEGER NOT NULL CHECK (fim_segundos > 0),
    duracao_segundos         INTEGER NOT NULL CHECK (duracao_segundos > 0),
    formato                  TEXT NOT NULL CHECK (formato IN ('horizontal', 'vertical', 'quadrado')),
    com_legenda              BOOLEAN NOT NULL DEFAULT false,
    com_marca_dagua          BOOLEAN NOT NULL DEFAULT false,
    status                   TEXT NOT NULL DEFAULT 'pendente' CHECK (status IN ('pendente', 'processando', 'concluido', 'erro')),
    progresso                INTEGER NOT NULL DEFAULT 0 CHECK (progresso BETWEEN 0 AND 100),
    mensagem_erro            TEXT,
    url_video_final          TEXT,
    url_thumbnail            TEXT,
    tamanho_bytes            BIGINT,
    tempo_processamento_ms   BIGINT,
    criado_em                TIMESTAMPTZ NOT NULL DEFAULT now(),
    atualizado_em             TIMESTAMPTZ NOT NULL DEFAULT now(),
    concluido_em              TIMESTAMPTZ,

    CONSTRAINT fim_apos_inicio CHECK (fim_segundos > inicio_segundos)
);

CREATE INDEX idx_cortes_usuario_id ON cortes (usuario_id);
CREATE INDEX idx_cortes_status ON cortes (status);
CREATE INDEX idx_cortes_criado_em ON cortes (criado_em);

-- Idempotência: evita dois jobs idênticos (mesmo usuário, vídeo e trecho)
-- rodando em paralelo. Índice único parcial, só enquanto o corte está ativo;
-- depois de concluído/erro o usuário pode pedir o mesmo corte de novo.
CREATE UNIQUE INDEX idx_cortes_idempotencia_ativo
    ON cortes (usuario_id, video_url, inicio_segundos, fim_segundos, formato)
    WHERE status IN ('pendente', 'processando');

CREATE TABLE logs_processamento (
    id         UUID PRIMARY KEY,
    corte_id   UUID NOT NULL REFERENCES cortes(id) ON DELETE CASCADE,
    etapa      TEXT NOT NULL,
    status     TEXT NOT NULL,
    detalhe    TEXT NOT NULL DEFAULT '',
    "timestamp" TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_logs_processamento_corte_id ON logs_processamento (corte_id);
