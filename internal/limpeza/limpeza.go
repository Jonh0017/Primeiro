// Package limpeza implementa a manutenção periódica citada nos requisitos
// da Fase 4: "Limpeza periódica de arquivos temporários e de clipes
// expirados" e o reset mensal de cota que ficou pendente desde a Fase 2.
//
// Fica num pacote próprio (não em internal/services, que hoje só tem
// wrappers finos sobre processos/IO externos) porque orquestra
// repositórios do banco + storage — mais parecido com internal/queue do
// que com internal/services.
package limpeza

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"cortes-live/internal/db"
	"cortes-live/internal/services"
)

type Service struct {
	cortesRepo   *db.CortesRepository
	usuariosRepo *db.UsuariosRepository
	storage      services.Storage
	retencao     time.Duration
	logger       *slog.Logger
}

func NewService(cortesRepo *db.CortesRepository, usuariosRepo *db.UsuariosRepository, storage services.Storage, retencaoDias int, logger *slog.Logger) *Service {
	return &Service{
		cortesRepo:   cortesRepo,
		usuariosRepo: usuariosRepo,
		storage:      storage,
		retencao:     time.Duration(retencaoDias) * 24 * time.Hour,
		logger:       logger,
	}
}

// Rodar executa uma passada de manutenção: reset de cotas vencidas +
// remoção de clipes expirados. Erros de uma etapa não impedem a outra —
// cada falha é logada e a próxima passada (agendada via ticker no worker)
// tenta de novo.
func (s *Service) Rodar(ctx context.Context) error {
	var erros []error

	if err := s.resetarCotas(ctx); err != nil {
		erros = append(erros, fmt.Errorf("reset de cotas: %w", err))
	}
	if err := s.removerClipesExpirados(ctx); err != nil {
		erros = append(erros, fmt.Errorf("remoção de clipes expirados: %w", err))
	}

	return errors.Join(erros...)
}

func (s *Service) resetarCotas(ctx context.Context) error {
	afetados, err := s.usuariosRepo.ResetarCotasVencidas(ctx, time.Now())
	if err != nil {
		return err
	}
	if afetados > 0 {
		s.logger.Info("cotas mensais resetadas", "usuarios_afetados", afetados)
	}
	return nil
}

func (s *Service) removerClipesExpirados(ctx context.Context) error {
	limite := time.Now().Add(-s.retencao)
	expirados, err := s.cortesRepo.ListarExpirados(ctx, limite)
	if err != nil {
		return err
	}
	if len(expirados) == 0 {
		return nil
	}

	s.logger.Info("removendo clipes expirados", "quantidade", len(expirados), "retencao", s.retencao)

	for _, corte := range expirados {
		for _, chave := range []*string{corte.URLVideoFinal, corte.URLThumbnail, corte.URLLegenda} {
			if chave == nil {
				continue
			}
			if err := s.storage.Delete(ctx, *chave); err != nil {
				// Best-effort: um objeto que já não existe no storage não
				// pode travar a limpeza da linha no banco.
				s.logger.Warn("falha ao remover objeto expirado do storage", "chave", *chave, "erro", err)
			}
		}
		if err := s.cortesRepo.DeletarComoSistema(ctx, corte.ID); err != nil {
			s.logger.Error("falha ao remover corte expirado do banco", "corte_id", corte.ID, "erro", err)
		}
	}
	return nil
}
