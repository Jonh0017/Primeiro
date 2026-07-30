# Manifests Kubernetes (referência)

Estes manifests **não foram testados contra um cluster real** (não há um
disponível neste ambiente de desenvolvimento) — são um ponto de partida
correto e idiomático, no mesmo espírito dos `Dockerfile.*`/`docker-compose.yml`
da raiz do projeto: escritos para o padrão da stack, prontos para ajuste
fino quando alguém for de fato aplicá-los (`kubectl apply -f deployments/`)
num cluster.

## O que tem aqui

| Arquivo | O que faz |
|---|---|
| `namespace.yaml` | Namespace `cortes-live` |
| `configmap.yaml` | Variáveis de ambiente não-sensíveis (mesmas do `.env.example`) |
| `secret.example.yaml` | Template do Secret com `DATABASE_URL`, `JWT_SECRET`, credenciais do MinIO/OAuth etc. — **copie para `secret.yaml`, preencha com valores reais e NUNCA commite o resultado** (já está no `.gitignore` da raiz via `deployments/secret.yaml`) |
| `migrate-job.yaml` | `Job` que roda `/app/migrate up` antes da API/worker subirem (equivalente ao serviço `migrate` do docker-compose) |
| `api-deployment.yaml` + `api-service.yaml` | API HTTP, 2 réplicas, `livenessProbe`/`readinessProbe` em `/health` |
| `worker-deployment.yaml` | Worker, **3 réplicas por padrão** — é o requisito "múltiplos workers" da Fase 4: o asynq distribui as tasks do Redis entre as réplicas automaticamente, sem nenhuma coordenação extra no código |

## O que **não** tem aqui (de propósito)

PostgreSQL, Redis e MinIO **não têm manifest próprio**. Em produção, a
escolha comum é usar serviços gerenciados (RDS/Cloud SQL, ElastiCache/Memorystore,
S3) ou operators dedicados (ex.: Zalando/CloudNativePG para Postgres,
Redis Operator, MinIO Operator) em vez de StatefulSets escritos à mão —
são componentes com estado, replicação e backup não-triviais, fora do
escopo de manifests de referência para a API/worker. Aponte
`DATABASE_URL`/`REDIS_URL`/`MINIO_ENDPOINT` no Secret/ConfigMap para o que
for usado.

## Uso

```bash
kubectl apply -f deployments/namespace.yaml
kubectl apply -f deployments/configmap.yaml
cp deployments/secret.example.yaml deployments/secret.yaml
# edite deployments/secret.yaml com valores reais
kubectl apply -f deployments/secret.yaml
kubectl apply -f deployments/migrate-job.yaml
kubectl wait --for=condition=complete job/cortes-live-migrate -n cortes-live --timeout=120s
kubectl apply -f deployments/api-deployment.yaml -f deployments/api-service.yaml
kubectl apply -f deployments/worker-deployment.yaml
```

As imagens referenciadas (`ghcr.io/seu-usuario/cortes-live-api`,
`...-worker`) são placeholders — troque pelo registry real depois de
buildar e publicar `Dockerfile.api`/`Dockerfile.worker`.
