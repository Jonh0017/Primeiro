package handlers

import (
	"net/http"

	"cortes-live/internal/auth"
	"cortes-live/internal/handlers/respond"
)

// OAuthGoogleIniciar redireciona para a tela de consentimento do Google.
func (h *AuthHandler) OAuthGoogleIniciar(w http.ResponseWriter, r *http.Request) {
	h.iniciarOAuth(w, r, "google", h.googleProvider)
}

// OAuthTwitchIniciar redireciona para a tela de consentimento da Twitch.
func (h *AuthHandler) OAuthTwitchIniciar(w http.ResponseWriter, r *http.Request) {
	h.iniciarOAuth(w, r, "twitch", h.twitchProvider)
}

func (h *AuthHandler) iniciarOAuth(w http.ResponseWriter, r *http.Request, nomeProvider string, provider auth.Provider) {
	if provider == nil {
		respond.Erro(w, http.StatusServiceUnavailable, "oauth_nao_configurado",
			"login via "+nomeProvider+" não está configurado neste ambiente (faltam as credenciais OAuth)")
		return
	}

	state, err := auth.AssinarState(h.stateSecret, nomeProvider)
	if err != nil {
		h.logger.Error("falha ao gerar state do oauth", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível iniciar o login")
		return
	}

	http.Redirect(w, r, provider.AuthCodeURL(state), http.StatusFound)
}

// OAuthCallback atende tanto Google quanto Twitch: o `state` assinado (ver
// internal/auth/state.go) carrega qual dos dois originou o fluxo, então
// o contrato da API usa uma única rota GET /auth/callback, como pedido.
//
// Como a Fase 3 (frontend) ainda não existe, a resposta aqui é o JSON com
// os tokens diretamente (200), em vez de um redirect para uma página do
// frontend com os tokens — trocar isso por um redirect é a única mudança
// necessária quando o frontend chegar.
func (h *AuthHandler) OAuthCallback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if code == "" {
		respond.Erro(w, http.StatusBadRequest, "code_ausente", "parâmetro 'code' ausente")
		return
	}

	nomeProvider, err := auth.VerificarState(h.stateSecret, state)
	if err != nil {
		respond.Erro(w, http.StatusBadRequest, "state_invalido", "state do oauth inválido ou expirado")
		return
	}

	var provider auth.Provider
	switch nomeProvider {
	case "google":
		provider = h.googleProvider
	case "twitch":
		provider = h.twitchProvider
	default:
		respond.Erro(w, http.StatusBadRequest, "provider_desconhecido", "provedor oauth desconhecido")
		return
	}
	if provider == nil {
		respond.Erro(w, http.StatusServiceUnavailable, "oauth_nao_configurado", "provedor oauth não está configurado neste ambiente")
		return
	}

	perfil, err := provider.TrocarCodigo(ctx, code)
	if err != nil {
		h.logger.Warn("falha na troca de código oauth", "provider", nomeProvider, "erro", err)
		respond.Erro(w, http.StatusUnprocessableEntity, "oauth_falhou", "não foi possível concluir o login com "+nomeProvider)
		return
	}

	usuario, err := h.usuariosRepo.BuscarOuCriarPorOAuth(ctx, perfil.Email, perfil.Nome, perfil.AvatarURL, nomeProvider)
	if err != nil {
		h.logger.Error("falha ao buscar/criar usuário oauth", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível concluir o login")
		return
	}

	resp, err := h.gerarParDeTokens(ctx, usuario)
	if err != nil {
		h.logger.Error("falha ao gerar tokens", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível concluir o login")
		return
	}

	respond.JSON(w, http.StatusOK, resp)
}
