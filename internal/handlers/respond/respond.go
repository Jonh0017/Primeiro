// Package respond centraliza a serialização de respostas HTTP (sucesso e
// erro) para que todo handler e middleware fale o mesmo formato JSON.
package respond

import (
	"encoding/json"
	"net/http"
)

// ErroBody é o envelope padrão de erro devolvido por qualquer endpoint da API.
type ErroBody struct {
	Erro struct {
		Codigo   string `json:"codigo"`
		Mensagem string `json:"mensagem"`
	} `json:"erro"`
}

// JSON serializa v com o status HTTP informado.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// Erro serializa um ErroBody. `codigo` é uma string estável usada por
// clientes para tratamento programático (ex.: "url_invalida"); `mensagem`
// é o texto amigável exibido ao usuário.
func Erro(w http.ResponseWriter, status int, codigo, mensagem string) {
	var body ErroBody
	body.Erro.Codigo = codigo
	body.Erro.Mensagem = mensagem
	JSON(w, status, body)
}
