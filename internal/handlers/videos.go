package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"cortes-live/internal/handlers/respond"
	"cortes-live/internal/services"
)

// VideosHandler expõe utilidades sobre vídeos que não envolvem criar um
// corte (ainda), como consulta de metadados.
type VideosHandler struct {
	downloadSvc *services.DownloadService
	logger      *slog.Logger
}

func NewVideosHandler(downloadSvc *services.DownloadService, logger *slog.Logger) *VideosHandler {
	return &VideosHandler{downloadSvc: downloadSvc, logger: logger}
}

type videoInfoRequest struct {
	VideoURL string `json:"video_url"`
}

type videoInfoResponse struct {
	Titulo          string `json:"titulo"`
	DuracaoSegundos int    `json:"duracao_segundos"`
	Plataforma      string `json:"plataforma"`
	ThumbnailURL    string `json:"thumbnail_url"`
}

// Info retorna metadados do vídeo (título, duração, thumbnail, plataforma)
// via `yt-dlp --dump-json`, sem baixar nenhum byte de mídia. Usado pelo
// frontend para popular o player/timeline antes do usuário confirmar o corte.
func (h *VideosHandler) Info(w http.ResponseWriter, r *http.Request) {
	var req videoInfoRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respond.Erro(w, http.StatusBadRequest, "corpo_invalido", "corpo da requisição não é um JSON válido")
		return
	}

	info, err := h.downloadSvc.ObterInfo(r.Context(), req.VideoURL)
	if err != nil {
		if errors.Is(err, services.ErrURLInvalida) {
			respond.Erro(w, http.StatusBadRequest, "url_invalida", err.Error())
			return
		}
		if errors.Is(err, services.ErrPlataformaNaoSuportada) {
			respond.Erro(w, http.StatusUnprocessableEntity, "plataforma_nao_suportada", err.Error())
			return
		}
		respond.Erro(w, http.StatusUnprocessableEntity, "video_indisponivel",
			"não foi possível acessar o vídeo — verifique se ele é público e ainda está disponível")
		return
	}

	respond.JSON(w, http.StatusOK, videoInfoResponse{
		Titulo:          info.Titulo,
		DuracaoSegundos: info.DuracaoSegundos,
		Plataforma:      string(info.Plataforma),
		ThumbnailURL:    info.ThumbnailURL,
	})
}
