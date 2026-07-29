// Package auth reúne toda a lógica de autenticação: hash de senha, JWT de
// acesso, refresh tokens opacos e login social (OAuth Google/Twitch).
package auth

import "golang.org/x/crypto/bcrypt"

// bcrypt em vez de argon2 (spec permite qualquer um dos dois): bcrypt é
// mais simples de usar corretamente (custo único, sem parâmetros de
// memória/paralelismo para calibrar) e continua adequado para hash de
// senha de usuário em 2026 — argon2id só vale a complexidade extra quando
// já se está otimizando contra ataques com GPU em escala maior que a de
// um MVP.
const custoBcrypt = bcrypt.DefaultCost

// HashSenha gera o hash bcrypt a ser persistido em usuarios.senha_hash.
func HashSenha(senha string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(senha), custoBcrypt)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// VerificarSenha compara a senha em texto puro com o hash armazenado.
func VerificarSenha(hash, senha string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(senha)) == nil
}
