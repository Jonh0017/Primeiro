package db

import "errors"

// Erros de domínio da camada de persistência. Os handlers HTTP traduzem
// estes erros para códigos HTTP (404, 409, ...) sem precisar conhecer
// detalhes do pgx/Postgres (ex.: código de unique_violation).
var (
	ErrNaoEncontrado     = errors.New("registro não encontrado")
	ErrDuplicado         = errors.New("já existe um corte idêntico em processamento")
	ErrEmailJaCadastrado = errors.New("já existe um usuário com este email")
)
