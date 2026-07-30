package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"cortes-live/internal/db"
	"cortes-live/internal/handlers/respond"
	custommw "cortes-live/internal/middleware"
	"cortes-live/internal/models"
	"cortes-live/internal/queue"
	"cortes-live/internal/services"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CortesHandler implementa os endpoints de /cortes descritos no contrato da API.
type CortesHandler struct {
	cortesRepo         *db.CortesRepository
	usuariosRepo       *db.UsuariosRepository
	queueClient        *queue.Client
	downloadSvc        *services.DownloadService
	subtitleSvc        *services.SubtitleService // só usado aqui para checar Configurado() antes de enfileirar
	storage            services.Storage
	pool               *pgxpool.Pool // usado só pelo SSE (LISTEN/NOTIFY) — ver cortes_stream.go
	watermarkPath      string        // vazio = marca d'água não configurada no ambiente
	maxDuracaoSegundos int
	jobTimeout         time.Duration
	logger             *slog.Logger
}

func NewCortesHandler(
	cortesRepo *db.CortesRepository,
	usuariosRepo *db.UsuariosRepository,
	queueClient *queue.Client,
	downloadSvc *services.DownloadService,
	subtitleSvc *services.SubtitleService,
	storage services.Storage,
	pool *pgxpool.Pool,
	watermarkPath string,
	maxDuracaoSegundos int,
	jobTimeout time.Duration,
	logger *slog.Logger,
) *CortesHandler {
	return &CortesHandler{
		cortesRepo:         cortesRepo,
		usuariosRepo:       usuariosRepo,
		queueClient:        queueClient,
		downloadSvc:        downloadSvc,
		subtitleSvc:        subtitleSvc,
		storage:            storage,
		pool:               pool,
		watermarkPath:      watermarkPath,
		maxDuracaoSegundos: maxDuracaoSegundos,
		jobTimeout:         jobTimeout,
		logger:             logger,
	}
}

type criarCorteRequest struct {
	VideoURL      string `json:"video_url"`
	Inicio        int    `json:"inicio"`
	Fim           int    `json:"fim"`
	Formato       string `json:"formato"`
	ComLegenda    bool   `json:"com_legenda"`
	ComMarcaDagua bool   `json:"com_marca_dagua"`
}

type criarCorteResponse struct {
	JobID  string `json:"job_id"`
	Status string `json:"status"`
}

// Criar valida a requisição, cria o job com status "pendente" e enfileira
// o processamento — NUNCA processa vídeo de forma síncrona aqui, apenas
// consulta metadados (yt-dlp --dump-json) para validar o intervalo pedido.
func (h *CortesHandler) Criar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	usuarioID, _ := custommw.UsuarioIDFromContext(ctx)

	var req criarCorteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respond.Erro(w, http.StatusBadRequest, "corpo_invalido", "corpo da requisição não é um JSON válido")
		return
	}

	formato := models.FormatoSaida(req.Formato)
	if !models.FormatoValido(formato) {
		respond.Erro(w, http.StatusUnprocessableEntity, "formato_invalido", "formato deve ser horizontal, vertical ou quadrado")
		return
	}
	if req.Inicio < 0 || req.Fim <= req.Inicio {
		respond.Erro(w, http.StatusUnprocessableEntity, "intervalo_invalido", "fim deve ser maior que início, e início não pode ser negativo")
		return
	}
	duracao := req.Fim - req.Inicio
	if duracao > h.maxDuracaoSegundos {
		respond.Erro(w, http.StatusUnprocessableEntity, "duracao_excede_limite",
			"a duração do corte excede o limite permitido pelo seu plano")
		return
	}
	// Legendas/marca d'água dependem de binários e arquivos configurados
	// no ambiente (whisper.cpp+modelo, PNG da marca d'água). Recusar aqui
	// (422, antes de enfileirar) é melhor do que deixar o job falhar
	// minutos depois no worker por falta de configuração.
	if req.ComLegenda && !h.subtitleSvc.Configurado() {
		respond.Erro(w, http.StatusUnprocessableEntity, "legendas_nao_configuradas",
			"legendas automáticas não estão configuradas neste ambiente (falta WHISPER_MODEL_PATH)")
		return
	}
	if req.ComMarcaDagua && h.watermarkPath == "" {
		respond.Erro(w, http.StatusUnprocessableEntity, "marca_dagua_nao_configurada",
			"marca d'água não está configurada neste ambiente (falta WATERMARK_PATH)")
		return
	}

	usuario, err := h.usuariosRepo.BuscarPorID(ctx, usuarioID)
	if err != nil {
		h.logger.Error("falha ao buscar usuário autenticado", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível validar sua conta")
		return
	}
	if usuario.CotaUsada >= usuario.CotaMensal {
		respond.Erro(w, http.StatusForbidden, "cota_excedida",
			"você atingiu o limite de cortes do seu plano neste período")
		return
	}

	plataforma, err := services.DetectarPlataforma(req.VideoURL)
	if err != nil {
		respond.Erro(w, http.StatusUnprocessableEntity, "url_invalida", err.Error())
		return
	}

	// Consulta metadados (sem baixar mídia) para (a) validar que o vídeo
	// existe/está acessível e (b) garantir que o intervalo pedido cabe
	// dentro da duração real do vídeo.
	info, err := h.downloadSvc.ObterInfo(ctx, req.VideoURL)
	if err != nil {
		respond.Erro(w, http.StatusUnprocessableEntity, "video_indisponivel",
			"não foi possível acessar o vídeo — verifique se ele é público e ainda está disponível")
		return
	}
	if info.DuracaoSegundos > 0 && req.Fim > info.DuracaoSegundos {
		respond.Erro(w, http.StatusUnprocessableEntity, "fim_alem_da_duracao",
			"o fim do corte ultrapassa a duração do vídeo original")
		return
	}

	corte := &models.Corte{
		ID:              uuid.New(),
		UsuarioID:       usuarioID,
		VideoURL:        req.VideoURL,
		Plataforma:      plataforma,
		TituloOriginal:  info.Titulo,
		InicioSegundos:  req.Inicio,
		FimSegundos:     req.Fim,
		DuracaoSegundos: duracao,
		Formato:         formato,
		ComLegenda:      req.ComLegenda,
		ComMarcaDagua:   req.ComMarcaDagua,
		Status:          models.StatusPendente,
		Progresso:       0,
	}

	if err := h.cortesRepo.Criar(ctx, corte); err != nil {
		if errors.Is(err, db.ErrDuplicado) {
			respond.Erro(w, http.StatusConflict, "corte_duplicado", "já existe um corte idêntico em processamento")
			return
		}
		h.logger.Error("falha ao criar corte", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível criar o corte")
		return
	}

	if err := h.queueClient.EnfileirarProcessarCorte(ctx, corte.ID, h.jobTimeout); err != nil {
		msg := "falha ao enfileirar processamento"
		_ = h.cortesRepo.AtualizarStatus(ctx, corte.ID, models.StatusErro, 0, &msg)
		h.logger.Error("falha ao enfileirar corte", "corte_id", corte.ID, "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível iniciar o processamento")
		return
	}

	// Incrementa a cota após o job estar criado e enfileirado com sucesso.
	// Não é atômico com a criação do corte (duas escritas separadas) — uma
	// falha aqui não desfaz o job, só deixa a cota levemente desatualizada.
	// Aceitável para o MVP; uma versão mais rígida envolveria uma
	// transação cobrindo os dois repositórios.
	if err := h.usuariosRepo.IncrementarCotaUsada(ctx, usuarioID); err != nil {
		h.logger.Warn("falha ao incrementar cota usada", "usuario_id", usuarioID, "erro", err)
	}

	respond.JSON(w, http.StatusAccepted, criarCorteResponse{
		JobID:  corte.ID.String(),
		Status: string(corte.Status),
	})
}

// Listar retorna os cortes do usuário autenticado, paginados e
// opcionalmente filtrados por status.
func (h *CortesHandler) Listar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	usuarioID, _ := custommw.UsuarioIDFromContext(ctx)

	pagina := parseIntDefault(r.URL.Query().Get("pagina"), 1, 1, 1_000_000)
	porPagina := parseIntDefault(r.URL.Query().Get("por_pagina"), 20, 1, 100)

	var statusFiltro *models.StatusCorte
	if s := r.URL.Query().Get("status"); s != "" {
		st := models.StatusCorte(s)
		statusFiltro = &st
	}

	resultado, err := h.cortesRepo.Listar(ctx, usuarioID, statusFiltro, porPagina, (pagina-1)*porPagina)
	if err != nil {
		h.logger.Error("falha ao listar cortes", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível listar os cortes")
		return
	}

	itens := make([]corteResponse, 0, len(resultado.Itens))
	for i := range resultado.Itens {
		itens = append(itens, h.paraResposta(ctx, &resultado.Itens[i]))
	}

	respond.JSON(w, http.StatusOK, listarCortesResponse{
		Itens:     itens,
		Pagina:    pagina,
		PorPagina: porPagina,
		Total:     resultado.Total,
	})
}

// Detalhe retorna um corte específico com status/progresso atual.
func (h *CortesHandler) Detalhe(w http.ResponseWriter, r *http.Request) {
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
		h.logger.Error("falha ao buscar corte", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível buscar o corte")
		return
	}

	respond.JSON(w, http.StatusOK, h.paraResposta(ctx, corte))
}

// Download redireciona (302) para uma URL assinada de curta duração do
// vídeo final. Nunca persistimos a URL assinada — ela é gerada sob demanda
// a partir da chave do objeto guardada no banco.
func (h *CortesHandler) Download(w http.ResponseWriter, r *http.Request) {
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

	if corte.Status != models.StatusConcluido || corte.URLVideoFinal == nil {
		respond.Erro(w, http.StatusConflict, "corte_nao_concluido", "o corte ainda não terminou de processar")
		return
	}

	url, err := h.storage.PresignedURL(ctx, *corte.URLVideoFinal, 15*time.Minute)
	if err != nil {
		h.logger.Error("falha ao gerar url assinada", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível gerar o link de download")
		return
	}

	http.Redirect(w, r, url, http.StatusFound)
}

// Deletar remove o corte e, best-effort, os arquivos associados no storage.
func (h *CortesHandler) Deletar(w http.ResponseWriter, r *http.Request) {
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

	if corte.URLVideoFinal != nil {
		if err := h.storage.Delete(ctx, *corte.URLVideoFinal); err != nil {
			h.logger.Warn("falha ao remover vídeo do storage", "erro", err)
		}
	}
	if corte.URLThumbnail != nil {
		if err := h.storage.Delete(ctx, *corte.URLThumbnail); err != nil {
			h.logger.Warn("falha ao remover thumbnail do storage", "erro", err)
		}
	}

	if err := h.cortesRepo.Deletar(ctx, id, usuarioID); err != nil {
		if errors.Is(err, db.ErrNaoEncontrado) {
			respond.Erro(w, http.StatusNotFound, "corte_nao_encontrado", "corte não encontrado")
			return
		}
		h.logger.Error("falha ao deletar corte", "erro", err)
		respond.Erro(w, http.StatusInternalServerError, "erro_interno", "não foi possível remover o corte")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func parseIntDefault(raw string, padrao, min, max int) int {
	if raw == "" {
		return padrao
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < min || v > max {
		return padrao
	}
	return v
}
