package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"cortes-live/internal/db"
	"cortes-live/internal/handlers/respond"
	custommw "cortes-live/internal/middleware"
	"cortes-live/internal/models"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Stream implementa GET /cortes/{id}/stream via Server-Sent Events. Em vez
// de fazer polling no Postgres, dá LISTEN num canal que um trigger no
// banco alimenta via pg_notify a cada UPDATE em `cortes` (ver migration
// 000003_notificar_cortes) — o worker não precisa saber nada sobre SSE,
// simplesmente atualiza o corte normalmente e a notificação acontece
// como efeito colateral do UPDATE, no próprio Postgres.
func (h *CortesHandler) Stream(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	usuarioID, _ := custommw.UsuarioIDFromContext(ctx)

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		respond.Erro(w, http.StatusBadRequest, "id_invalido", "id do corte é inválido")
		return
	}

	corte, err := h.cortesRepo.BuscarPorID(ctx, id, usuarioID)
	if err != nil {
		if errors.Is(err, db.ErrNaoEncontrado) {
			respond.Erro(w, http.StatusNotFound, "corte_nao_encontrado", "corte não encontrado")
			return
		}
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível buscar o corte")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		respond.Erro(w, http.StatusInternalServerError, "sse_nao_suportado", "streaming não suportado por este servidor")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	enviarEvento := func(c *models.Corte) {
		payload, err := json.Marshal(h.paraResposta(ctx, c))
		if err != nil {
			return
		}
		fmt.Fprintf(w, "event: status\ndata: %s\n\n", payload)
		flusher.Flush()
	}

	// Estado atual imediatamente — o cliente não precisa esperar a
	// próxima mudança para saber onde o corte está agora.
	enviarEvento(corte)
	if corte.Status == models.StatusConcluido || corte.Status == models.StatusErro {
		return
	}

	conn, err := h.pool.Acquire(ctx)
	if err != nil {
		h.logger.Error("sse: falha ao obter conexão dedicada", "erro", err)
		return
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "LISTEN corte_atualizacoes"); err != nil {
		h.logger.Error("sse: falha ao dar LISTEN", "erro", err)
		return
	}

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			// Comentário SSE (linha iniciada com ':'): mantém a conexão
			// viva através de proxies/load balancers com timeout de
			// idle, sem que o cliente interprete como um evento real.
			fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		default:
			notifCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
			notif, err := conn.Conn().WaitForNotification(notifCtx)
			cancel()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue // timeout do WaitForNotification: volta pro select (heartbeat/ctx-done)
			}

			var evento struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal([]byte(notif.Payload), &evento); err != nil || evento.ID != id.String() {
				continue
			}

			atualizado, err := h.cortesRepo.BuscarPorID(ctx, id, usuarioID)
			if err != nil {
				continue
			}
			enviarEvento(atualizado)
			if atualizado.Status == models.StatusConcluido || atualizado.Status == models.StatusErro {
				return
			}
		}
	}
}
