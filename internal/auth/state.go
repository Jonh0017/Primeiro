package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var ErrStateInvalido = errors.New("state do oauth inválido ou expirado")

// AssinarState gera o parâmetro `state` do fluxo OAuth, protegendo contra
// CSRF (garante que o callback só aceita um fluxo que a própria API
// iniciou) e carregando qual provedor (google/twitch) originou o pedido —
// necessário porque o contrato da API usa um único GET /auth/callback
// para os dois provedores, em vez de uma rota por provedor.
//
// Formato: "<provider>.<nonce>.<expira_unix>.<assinatura_hmac>", tudo
// base64url. Não é JWT de propósito: é um valor de uso único e efêmero
// (minutos), um HMAC simples é suficiente e evita depender da mesma lib
// de JWT para um caso de uso completamente diferente.
func AssinarState(segredo []byte, provider string) (string, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("auth: falha ao gerar nonce do state: %w", err)
	}
	expira := time.Now().Add(10 * time.Minute).Unix()

	payload := fmt.Sprintf("%s.%s.%d", provider, base64.RawURLEncoding.EncodeToString(nonce), expira)
	assinatura := assinar(segredo, payload)

	return payload + "." + assinatura, nil
}

// VerificarState valida a assinatura e a expiração, retornando o provider.
func VerificarState(segredo []byte, state string) (provider string, err error) {
	partes := strings.Split(state, ".")
	if len(partes) != 4 {
		return "", ErrStateInvalido
	}
	provider, _, expiraStr, assinaturaRecebida := partes[0], partes[1], partes[2], partes[3]

	payload := strings.Join(partes[:3], ".")
	assinaturaEsperada := assinar(segredo, payload)
	if subtle.ConstantTimeCompare([]byte(assinaturaRecebida), []byte(assinaturaEsperada)) != 1 {
		return "", ErrStateInvalido
	}

	expira, err := strconv.ParseInt(expiraStr, 10, 64)
	if err != nil || time.Now().Unix() > expira {
		return "", ErrStateInvalido
	}

	return provider, nil
}

func assinar(segredo []byte, payload string) string {
	mac := hmac.New(sha256.New, segredo)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
