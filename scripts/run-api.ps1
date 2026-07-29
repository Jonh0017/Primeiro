# Roda a API localmente (equivalente a `make run-api`).
# Pressupoe que voce esta na raiz do projeto (cortes-live/) e que existe um
# arquivo .env (copie de .env.example) - o proprio binario Go carrega o
# .env automaticamente via godotenv.
go run ./cmd/api
