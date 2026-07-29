package models

import (
	"time"

	"github.com/google/uuid"
)

// LogProcessamento audita cada etapa do pipeline do worker (download, corte,
// thumbnail, upload...). Separado da tabela `cortes` porque é
// append-only e tem cardinalidade N:1 (várias linhas por corte).
type LogProcessamento struct {
	ID        uuid.UUID
	CorteID   uuid.UUID
	Etapa     string // "download" | "encode" | "thumbnail" | "upload" | ...
	Status    string // "iniciado" | "concluido" | "erro"
	Detalhe   string
	Timestamp time.Time
}
