package handlers

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"cortes-live/internal/db"
	"cortes-live/internal/handlers/respond"
	custommw "cortes-live/internal/middleware"
	"cortes-live/internal/models"
)

// BillingHandler expõe a infraestrutura de plano/cota SEM integração real
// de pagamento — não há gateway (Stripe/Mercado Pago/etc.) plugado nesta
// versão. POST /billing/upgrade troca o plano imediatamente, simulando o
// que um webhook de pagamento confirmado faria depois. É o ponto de
// entrada pronto para plugar um gateway real: trocar a chamada direta a
// usuariosRepo.AtualizarPlano por "criar sessão de checkout" e mover essa
// troca de plano para o handler do webhook de confirmação.
type BillingHandler struct {
	usuariosRepo *db.UsuariosRepository
	logger       *slog.Logger
}

func NewBillingHandler(usuariosRepo *db.UsuariosRepository, logger *slog.Logger) *BillingHandler {
	return &BillingHandler{usuariosRepo: usuariosRepo, logger: logger}
}

// cotaMensalPorPlano define quantos cortes cada plano permite por período.
// Centralizado aqui em vez de aceitar cota_mensal como input do cliente —
// o valor por plano é uma decisão do produto, não algo que o usuário pede.
var cotaMensalPorPlano = map[models.Plano]int{
	models.PlanoFree: 20,
	models.PlanoPro:  200,
}

type planoResponse struct {
	Plano      string `json:"plano"`
	CotaMensal int    `json:"cota_mensal"`
	CotaUsada  int    `json:"cota_usada"`
}

// Consultar retorna o plano e o consumo de cota atuais do usuário.
func (h *BillingHandler) Consultar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	usuarioID, _ := custommw.UsuarioIDFromContext(ctx)

	usuario, err := h.usuariosRepo.BuscarPorID(ctx, usuarioID)
	if err != nil {
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível consultar seu plano")
		return
	}

	respond.JSON(w, http.StatusOK, planoResponse{
		Plano:      string(usuario.Plano),
		CotaMensal: usuario.CotaMensal,
		CotaUsada:  usuario.CotaUsada,
	})
}

type upgradeRequest struct {
	Plano string `json:"plano"`
}

// Upgrade troca o plano do usuário. Sem gateway de pagamento real — ver
// comentário do tipo BillingHandler.
func (h *BillingHandler) Upgrade(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	usuarioID, _ := custommw.UsuarioIDFromContext(ctx)

	var req upgradeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respond.Erro(w, http.StatusBadRequest, "corpo_invalido", "corpo da requisição não é um JSON válido")
		return
	}

	plano := models.Plano(req.Plano)
	cotaMensal, ok := cotaMensalPorPlano[plano]
	if !ok {
		respond.Erro(w, http.StatusUnprocessableEntity, "plano_invalido", "plano deve ser 'free' ou 'pro'")
		return
	}

	if err := h.usuariosRepo.AtualizarPlano(ctx, usuarioID, plano, cotaMensal); err != nil {
		h.logger.Error("falha ao atualizar plano", "usuario_id", usuarioID, "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível atualizar seu plano")
		return
	}

	respond.JSON(w, http.StatusOK, planoResponse{Plano: string(plano), CotaMensal: cotaMensal})
}
