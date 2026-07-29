package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
)

// Refresh tokens são opacos (bytes aleatórios, não JWT) por design: só a
// hash SHA-256 é persistida no banco (ver migration 000002), então um
// dump do banco não permite forjar uma sessão. Revogação/rotação viram um
// simples UPDATE, sem precisar de blocklist de JWTs.

// GerarTokenOpaco cria um refresh token de 256 bits, codificado em base64url.
func GerarTokenOpaco() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: falha ao gerar refresh token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken retorna o SHA-256 (hex) do token, a forma como ele é
// persistido. SHA-256 (não bcrypt) aqui é intencional: o token já é
// aleatório de alta entropia (256 bits), então não há necessidade de um
// hash lento/custoso como para senhas — o objetivo é só evitar guardar o
// valor em texto puro.
func HashToken(token string) string {
	soma := sha256.Sum256([]byte(token))
	return hex.EncodeToString(soma[:])
}
