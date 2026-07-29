package handlers

import (
	"encoding/json"
	"net/http"
	"net/url"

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
// Ao concluir, redireciona para "{FRONTEND_URL}/oauth/callback#data=...",
// com os tokens no *fragmento* da URL (depois do #), não na query string:
// fragmentos nunca são enviados ao servidor em requisições HTTP nem
// aparecem em logs de acesso — só o JavaScript do frontend, já carregado
// no navegador, consegue lê-los (via window.location.hash).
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

	dados, err := json.Marshal(resp)
	if err != nil {
		h.logger.Error("falha ao serializar tokens do oauth", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível concluir o login")
		return
	}

	destino := h.frontendURL + "/oauth/callback#data=" + url.QueryEscape(string(dados))
	http.Redirect(w, r, destino, http.StatusFound)
}
