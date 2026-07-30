package models

import (
	"time"

	"github.com/google/uuid"
)

// Plano representa o nível de assinatura do usuário (controla cota e limites).
type Plano string

const (
	PlanoFree Plano = "free"
	PlanoPro  Plano = "pro"
)

// Usuario é definido já na Fase 1 porque `cortes.usuario_id` é uma FK
// obrigatória no modelo de dados; a autenticação real chegou na Fase 2.
type Usuario struct {
	ID                uuid.UUID
	Email             string
	SenhaHash         *string // nil quando o usuário entrou via OAuth
	Nome              string
	ProvedorOAuth     *string // "google" | "twitch" | nil (email/senha)
	AvatarURL         *string
	Plano             Plano
	CotaMensal        int
	CotaUsada         int
	CotaPeriodoInicio time.Time // início do período de cota vigente (ver internal/services/limpeza.go)
	CriadoEm          time.Time
	AtualizadoEm      time.Time
}
