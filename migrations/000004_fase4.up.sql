-- Fase 4: legendas automáticas + reset periódico de cota.

-- Chave do objeto (.srt) no storage, gerada quando com_legenda=true.
-- Nullable: só existe depois que o worker processa a etapa de legendas.
ALTER TABLE cortes ADD COLUMN url_legenda TEXT;

-- Marca o início do período de cota vigente do usuário. O job de limpeza
-- periódica (ver internal/services/limpeza.go) zera cota_usada e avança
-- esta data sempre que ela cair num mês anterior ao atual — implementa o
-- "reset mensal de cota via cron" citado como pendência nas fases 2 e 3.
ALTER TABLE usuarios ADD COLUMN cota_periodo_inicio DATE NOT NULL DEFAULT CURRENT_DATE;
