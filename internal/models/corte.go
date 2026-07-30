package models

import (
	"time"

	"github.com/google/uuid"
)

// Plataforma identifica a origem do vídeo. Mantido como tipo próprio (em vez
// de string solta) para que o compilador barre valores inválidos passados
// entre camadas.
type Plataforma string

const (
	PlataformaYouTube Plataforma = "youtube"
	PlataformaTwitch  Plataforma = "twitch"
)

// FormatoSaida define a proporção do vídeo final.
type FormatoSaida string

const (
	FormatoHorizontal FormatoSaida = "horizontal" // 16:9
	FormatoVertical   FormatoSaida = "vertical"   // 9:16 (Shorts/Reels/TikTok)
	FormatoQuadrado   FormatoSaida = "quadrado"   // 1:1
)

// StatusCorte representa as etapas do ciclo de vida assíncrono do job.
type StatusCorte string

const (
	StatusPendente    StatusCorte = "pendente"
	StatusProcessando StatusCorte = "processando"
	StatusConcluido   StatusCorte = "concluido"
	StatusErro        StatusCorte = "erro"
)

// Corte é a entidade central do domínio: um pedido de corte de live/VOD,
// que também funciona como o "job" rastreado pela fila asynq.
type Corte struct {
	ID                   uuid.UUID
	UsuarioID            uuid.UUID
	VideoURL             string
	Plataforma           Plataforma
	TituloOriginal       string
	InicioSegundos       int
	FimSegundos          int
	DuracaoSegundos      int
	Formato              FormatoSaida
	ComLegenda           bool
	ComMarcaDagua        bool
	Status               StatusCorte
	Progresso            int
	MensagemErro         *string
	URLVideoFinal        *string
	URLThumbnail         *string
	URLLegenda           *string
	TamanhoBytes         *int64
	TempoProcessamentoMs *int64
	CriadoEm             time.Time
	AtualizadoEm         time.Time
	ConcluidoEm          *time.Time
}

// PlataformaSuportada valida se a URL pertence a uma plataforma que sabemos
// processar. Chamado antes de qualquer os/exec para reduzir superfície de
// abuso (não adianta yt-dlp suportar N sites se só suportamos 2 no produto).
func PlataformaSuportada(p Plataforma) bool {
	switch p {
	case PlataformaYouTube, PlataformaTwitch:
		return true
	default:
		return false
	}
}

// FormatoValido valida o formato de saída solicitado.
func FormatoValido(f FormatoSaida) bool {
	switch f {
	case FormatoHorizontal, FormatoVertical, FormatoQuadrado:
		return true
	default:
		return false
	}
}
