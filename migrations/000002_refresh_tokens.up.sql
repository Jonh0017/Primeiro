-- Fase 2: autenticação. Refresh tokens são opacos (não são JWT) e só a
-- hash SHA-256 é persistida — o token em texto puro nunca toca o banco,
-- então um vazamento do banco não permite forjar sessões.

CREATE TABLE refresh_tokens (
    id           UUID PRIMARY KEY,
    usuario_id   UUID NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    criado_em    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expira_em    TIMESTAMPTZ NOT NULL,
    revogado_em  TIMESTAMPTZ
);

CREATE INDEX idx_refresh_tokens_usuario_id ON refresh_tokens (usuario_id);
CREATE INDEX idx_refresh_tokens_token_hash ON refresh_tokens (token_hash);
