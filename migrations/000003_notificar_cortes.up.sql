-- Fase 2: SSE de progresso (GET /cortes/{id}/stream).
--
-- Em vez de fazer o worker chamar explicitamente algo como "notificar
-- clientes" depois de cada UPDATE, colocamos um trigger no próprio
-- Postgres: qualquer UPDATE em `cortes` (venha do worker, de uma migração
-- futura, de um script administrativo, etc.) dispara um pg_notify. Isso
-- desacopla a notificação em tempo real da lógica de aplicação — o handler
-- HTTP só precisa dar LISTEN no canal e filtrar pelo id do corte.
CREATE OR REPLACE FUNCTION notificar_corte_atualizado() RETURNS trigger AS $$
BEGIN
    PERFORM pg_notify('corte_atualizacoes', json_build_object('id', NEW.id)::text);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_cortes_notificar
    AFTER UPDATE ON cortes
    FOR EACH ROW
    EXECUTE FUNCTION notificar_corte_atualizado();
