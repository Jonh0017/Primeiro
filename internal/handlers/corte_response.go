package handlers

import (
	"context"
	"fmt"
	"time"

	"cortes-live/internal/models"
)

// corteResponse é o DTO exposto pela API — deliberadamente separado da
// struct models.Corte para não vazar detalhes internos (ex.: a chave do
// objeto no bucket vira uma URL relativa de download, nunca a chave crua).
type corteResponse struct {
	ID                   string     `json:"id"`
	VideoURL             string     `json:"video_url"`
	Plataforma           string     `json:"plataforma"`
	TituloOriginal       string     `json:"titulo_original"`
	Inicio               int        `json:"inicio"`
	Fim                  int        `json:"fim"`
	Duracao              int        `json:"duracao"`
	Formato              string     `json:"formato"`
	ComLegenda           bool       `json:"com_legenda"`
	ComMarcaDagua        bool       `json:"com_marca_dagua"`
	Status               string     `json:"status"`
	Progresso            int        `json:"progresso"`
	MensagemErro         *string    `json:"mensagem_erro,omitempty"`
	ThumbnailURL         *string    `json:"thumbnail_url,omitempty"`
	LegendaURL           *string    `json:"legenda_url,omitempty"`
	DownloadURL          *string    `json:"download_url,omitempty"`
	TamanhoBytes         *int64     `json:"tamanho_bytes,omitempty"`
	TempoProcessamentoMs *int64     `json:"tempo_processamento_ms,omitempty"`
	CriadoEm             time.Time  `json:"criado_em"`
	AtualizadoEm         time.Time  `json:"atualizado_em"`
	ConcluidoEm          *time.Time `json:"concluido_em,omitempty"`
}

type listarCortesResponse struct {
	Itens     []corteResponse `json:"itens"`
	Pagina    int             `json:"pagina"`
	PorPagina int             `json:"por_pagina"`
	Total     int             `json:"total"`
}

// paraResposta converte o modelo de domínio no DTO da API. Para cortes
// concluídos, gera uma URL assinada de curta duração para a thumbnail
// (a do vídeo fica só atrás de GET /cortes/{id}/download, que sempre gera
// uma nova, evitando expor um link de vídeo completo já na listagem).
func (h *CortesHandler) paraResposta(ctx context.Context, c *models.Corte) corteResponse {
	resp := corteResponse{
		ID:                   c.ID.String(),
		VideoURL:             c.VideoURL,
		Plataforma:           string(c.Plataforma),
		TituloOriginal:       c.TituloOriginal,
		Inicio:               c.InicioSegundos,
		Fim:                  c.FimSegundos,
		Duracao:              c.DuracaoSegundos,
		Formato:              string(c.Formato),
		ComLegenda:           c.ComLegenda,
		ComMarcaDagua:        c.ComMarcaDagua,
		Status:               string(c.Status),
		Progresso:            c.Progresso,
		MensagemErro:         c.MensagemErro,
		TamanhoBytes:         c.TamanhoBytes,
		TempoProcessamentoMs: c.TempoProcessamentoMs,
		CriadoEm:             c.CriadoEm,
		AtualizadoEm:         c.AtualizadoEm,
		ConcluidoEm:          c.ConcluidoEm,
	}

	if c.Status == models.StatusConcluido {
		downloadURL := fmt.Sprintf("/cortes/%s/download", c.ID)
		resp.DownloadURL = &downloadURL

		if c.URLThumbnail != nil {
			if thumbURL, err := h.storage.PresignedURL(ctx, *c.URLThumbnail, 15*time.Minute); err == nil {
				resp.ThumbnailURL = &thumbURL
			}
		}
		if c.URLLegenda != nil {
			if legendaURL, err := h.storage.PresignedURL(ctx, *c.URLLegenda, 15*time.Minute); err == nil {
				resp.LegendaURL = &legendaURL
			}
		}
	}

	return resp
}
