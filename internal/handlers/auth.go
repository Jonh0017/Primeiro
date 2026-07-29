package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"time"

	"cortes-live/internal/auth"
	"cortes-live/internal/db"
	"cortes-live/internal/handlers/respond"
	"cortes-live/internal/models"

	"github.com/google/uuid"
)

// AuthHandler implementa /auth/registrar, /auth/login, /auth/refresh,
// /auth/logout e o fluxo OAuth (Google/Twitch).
type AuthHandler struct {
	usuariosRepo *db.UsuariosRepository
	refreshRepo  *db.RefreshTokensRepository
	jwtSvc       *auth.JWTService
	refreshTTL   time.Duration
	stateSecret  []byte
	frontendURL  string

	// nil quando as credenciais do provedor não estão configuradas
	// (GOOGLE_OAUTH_ID/SECRET, TWITCH_OAUTH_ID/SECRET vazios) — o endpoint
	// correspondente responde 503 em vez de derrubar o boot da API.
	googleProvider auth.Provider
	twitchProvider auth.Provider

	logger *slog.Logger
}

func NewAuthHandler(
	usuariosRepo *db.UsuariosRepository,
	refreshRepo *db.RefreshTokensRepository,
	jwtSvc *auth.JWTService,
	refreshTTL time.Duration,
	stateSecret []byte,
	frontendURL string,
	googleProvider auth.Provider,
	twitchProvider auth.Provider,
	logger *slog.Logger,
) *AuthHandler {
	return &AuthHandler{
		usuariosRepo:   usuariosRepo,
		refreshRepo:    refreshRepo,
		jwtSvc:         jwtSvc,
		refreshTTL:     refreshTTL,
		stateSecret:    stateSecret,
		frontendURL:    frontendURL,
		googleProvider: googleProvider,
		twitchProvider: twitchProvider,
		logger:         logger,
	}
}

type usuarioResponse struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Nome  string `json:"nome"`
	Plano string `json:"plano"`
}

type tokensResponse struct {
	Usuario      usuarioResponse `json:"usuario"`
	AccessToken  string          `json:"access_token"`
	RefreshToken string          `json:"refresh_token"`
}

func paraUsuarioResponse(u *models.Usuario) usuarioResponse {
	return usuarioResponse{ID: u.ID.String(), Email: u.Email, Nome: u.Nome, Plano: string(u.Plano)}
}

type criarSenhaRequest struct {
	Email string `json:"email"`
	Senha string `json:"senha"`
	Nome  string `json:"nome"`
}

// Registrar cria um novo usuário via email/senha.
func (h *AuthHandler) Registrar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req criarSenhaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respond.Erro(w, http.StatusBadRequest, "corpo_invalido", "corpo da requisição não é um JSON válido")
		return
	}

	if _, err := mail.ParseAddress(req.Email); err != nil {
		respond.Erro(w, http.StatusUnprocessableEntity, "email_invalido", "email inválido")
		return
	}
	if len(req.Senha) < 8 {
		respond.Erro(w, http.StatusUnprocessableEntity, "senha_fraca", "senha deve ter ao menos 8 caracteres")
		return
	}
	if req.Nome == "" {
		respond.Erro(w, http.StatusUnprocessableEntity, "nome_obrigatorio", "nome é obrigatório")
		return
	}

	hash, err := auth.HashSenha(req.Senha)
	if err != nil {
		h.logger.Error("falha ao gerar hash de senha", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível criar o usuário")
		return
	}

	usuario := &models.Usuario{
		ID:         uuid.New(),
		Email:      req.Email,
		SenhaHash:  &hash,
		Nome:       req.Nome,
		Plano:      models.PlanoFree,
		CotaMensal: 20,
	}

	if err := h.usuariosRepo.Criar(ctx, usuario); err != nil {
		if errors.Is(err, db.ErrEmailJaCadastrado) {
			respond.Erro(w, http.StatusConflict, "email_ja_cadastrado", "já existe uma conta com este email")
			return
		}
		h.logger.Error("falha ao criar usuário", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível criar o usuário")
		return
	}

	resp, err := h.gerarParDeTokens(ctx, usuario)
	if err != nil {
		h.logger.Error("falha ao gerar tokens", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "usuário criado, mas falhou o login automático — tente fazer login")
		return
	}

	respond.JSON(w, http.StatusCreated, resp)
}

// Login autentica por email/senha.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req criarSenhaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respond.Erro(w, http.StatusBadRequest, "corpo_invalido", "corpo da requisição não é um JSON válido")
		return
	}

	usuario, err := h.usuariosRepo.BuscarPorEmail(ctx, req.Email)
	if err != nil || usuario.SenhaHash == nil || !auth.VerificarSenha(*usuario.SenhaHash, req.Senha) {
		// Mesma mensagem para "email não existe", "usuário é OAuth-only" e
		// "senha errada" — não dar pistas de qual delas é o caso evita
		// enumeração de contas.
		respond.Erro(w, http.StatusUnauthorized, "credenciais_invalidas", "email ou senha incorretos")
		return
	}

	resp, err := h.gerarParDeTokens(ctx, usuario)
	if err != nil {
		h.logger.Error("falha ao gerar tokens", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível efetuar login")
		return
	}

	respond.JSON(w, http.StatusOK, resp)
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// Refresh valida o refresh token, o revoga (rotação: cada refresh token só
// pode ser usado uma vez) e emite um novo par.
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req refreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RefreshToken == "" {
		respond.Erro(w, http.StatusBadRequest, "corpo_invalido", "refresh_token é obrigatório")
		return
	}

	hash := auth.HashToken(req.RefreshToken)
	usuarioID, err := h.refreshRepo.UsuarioIDValido(ctx, hash)
	if err != nil {
		respond.Erro(w, http.StatusUnauthorized, "refresh_token_invalido", "refresh token inválido, expirado ou já utilizado")
		return
	}

	if err := h.refreshRepo.Revogar(ctx, hash); err != nil {
		h.logger.Warn("falha ao revogar refresh token antigo", "erro", err)
	}

	usuario, err := h.usuariosRepo.BuscarPorID(ctx, usuarioID)
	if err != nil {
		respond.Erro(w, http.StatusUnauthorized, "refresh_token_invalido", "usuário não encontrado")
		return
	}

	resp, err := h.gerarParDeTokens(ctx, usuario)
	if err != nil {
		h.logger.Error("falha ao gerar tokens", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível renovar a sessão")
		return
	}

	respond.JSON(w, http.StatusOK, resp)
}

// Logout revoga o refresh token informado. Idempotente por design: mesmo
// se o token já não existir/estiver revogado, responde 204.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RefreshToken == "" {
		respond.Erro(w, http.StatusBadRequest, "corpo_invalido", "refresh_token é obrigatório")
		return
	}

	if err := h.refreshRepo.Revogar(r.Context(), auth.HashToken(req.RefreshToken)); err != nil {
		h.logger.Warn("falha ao revogar refresh token no logout", "erro", err)
	}

	w.WriteHeader(http.StatusNoContent)
}

// gerarParDeTokens emite access+refresh e persiste a hash do refresh no
// banco. Usado por registro, login, refresh e login social — mantém a
// política de expiração/rotação num único lugar.
func (h *AuthHandler) gerarParDeTokens(ctx context.Context, usuario *models.Usuario) (tokensResponse, error) {
	accessToken, err := h.jwtSvc.GerarAccessToken(usuario.ID, usuario.Email)
	if err != nil {
		return tokensResponse{}, err
	}

	refreshToken, err := auth.GerarTokenOpaco()
	if err != nil {
		return tokensResponse{}, err
	}
	expiraEm := time.Now().Add(h.refreshTTL)
	if err := h.refreshRepo.Criar(ctx, usuario.ID, auth.HashToken(refreshToken), expiraEm); err != nil {
		return tokensResponse{}, err
	}

	return tokensResponse{
		Usuario:      paraUsuarioResponse(usuario),
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}, nil
}
