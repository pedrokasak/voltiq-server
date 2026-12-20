# CLAUDE.md — Voltiq

Leia este arquivo antes de qualquer tarefa. Define o contexto completo do projeto,
convenções e o que está pronto vs o que falta.

---

## O que é o Voltiq

SaaS B2B brasileiro para cálculo automático de balanço de energia e perdas técnicas
em transformadores de distribuição elétrica, seguindo o PRODIST Módulo 7 (ANEEL).

**Público-alvo:** Cooperativas de eletrificação rural e empresas de gestão de GD solar.
**Stack:** Go 1.26 (backend) + React/TypeScript/Vite (frontend) + PostgreSQL/TimescaleDB (Supabase) + Fly.io.
**Repositórios:**
- `voltiq-server` — backend Go (linha viva: `master`)
- `voltiq-web` — frontend React (trabalho em `develop`; `main` tem commits do Lovable que divergiram)
- `voltiq-sw` — meta-repo com os dois como submódulos (`server/`, `web/`) + `SDD/` + `AGENTS.md`

---

## Estado atual do projeto (Dezembro 2026)

Sprints 1–3 entregues em 30–31/out/2026: voltiq-server PR #7 (`master`),
voltiq-web PR #1 (`develop`) e voltiq-sw PR #1 (ponteiros dos submódulos).
Catálogo completo de rotas: `docs/endpoints.md`.

### ✅ Completo e funcionando (em código, testado em CI/local)
- Auth JWT + refresh + RLS + multitenancy; identidade da requisição em `internal/reqctx`
- Motor de cálculo PRODIST M7 (`internal/calc/`, cobertura 97%) + risco/anomalias
- RBAC por rota (`RequirePermission`); dados em R$ exigem `financial:view`
- CRUD de subestações, transformadores, UCs e leituras (`/consuming-units` paginado)
- Importação CSV/XLSX dinâmica: mapeamento de colunas, validação prévia, duplicatas,
  desfazer, reprocessar, recálculo automático, cadastro em massa de trafos e UCs
- Dashboards operacional e gerencial, mapa com `bbox`/`limit` (prioriza críticos)
- Relatórios: consolidado ANEEL, comparativo mensal, export de leituras, PDF + Excel
- Alertas por e-mail (Resend) e WhatsApp (Z-API), destinatários/grupos, histórico e reenvio
- Billing via Asaas: webhook, dunning, proration, fatura/boleto/PIX, métricas SaaS
- Painel master (SUPER_ADMIN): tenants, planos, status, trial, auditoria, MRR/ARR/churn/LTV/NRR
- Usuários, convites por e-mail, matriz de permissões (`/auth/me`, `/users`, `/roles`)
- Dados abertos da ANEEL: `/aneel/distributors` e `/aneel/tariffs` (tarifa B1, cache 24 h)
- Treinamento in-app: `/training/progress` e `/training/team`
- Agendador em processo com lock no Postgres (`internal/jobs/`): trial, dunning, métricas,
  retry de webhooks, retry de alertas e **balanço diário** (02:10 America/Sao_Paulo).
  Por isso `fly.toml` mantém `min_machines_running=1`
- Cache por tenant (15 s) de lista de trafos e dashboards; validado com 50 mil trafos
  (`scripts/load/`)
- Frontend (voltiq-web `develop`): todas as telas das sprints ligadas à API real, incluindo
  wizard de onboarding, `/settings` (usuários, permissões, empresa, subestações, auditoria),
  `/admin`, `/billing`, `/training`. `.env.production` já aponta para o Fly.io
- Backend no Fly.io: https://voltiq-sw-server.fly.dev (deploy manual; CI só testa)

### ⚠️ Pendente para produção
- Aplicar migrações 011, 012 e 013 no Supabase
- Configurar no Fly: `CORS_ALLOWED_ORIGINS`, `DASHBOARD_URL`, `COOKIE_SAMESITE=none`
  (front e API em domínios diferentes), `ZAPI_*`
- Fazer o deploy do backend com o código do PR #7 e publicar o frontend (Cloudflare Pages,
  usa `bun install --frozen-lockfile`)
- Asaas, Resend, Z-API e o portal da ANEEL nunca foram testados contra o serviço real
- voltiq-web: `main` e `develop` divergiram; decidir a reconciliação antes de publicar

### ❌ Não implementado
- Notificações in-app (sino + painel)
- Importação de CSV por e-mail (automatizada)
- Módulo GD Solar (Fase 2, ver `SDD/09-MODULO-GD/`)

---

## Arquitetura

```
server/
  cmd/api/main.go                    ← entry point, wiring
  internal/
    calc/                            ← motor PRODIST M7 (NÃO ALTERAR sem testes)
    delivery/
      handler/                       ← handlers HTTP por domínio
      middleware/                    ← auth, rate limit, tenant status, permissions
      router/router.go               ← todas as rotas registradas
    domain/                          ← tipos compartilhados
    app/                             ← app.Build: monta a aplicação (main e testes)
    aneel/                           ← cliente dos dados abertos da ANEEL (CKAN)
    email/                           ← provider Resend + templates HTML (templates/)
    notify/                          ← WhatsApp (Z-API)
    payment/                         ← gateway Asaas
    jobs/                            ← agendador com lock no Postgres
    reqctx/                          ← identidade da requisição (tenant, usuário, papel)
    ingestion/                       ← parser CSV/XLSX + schemas de importação
    repository/                      ← acesso ao banco (+ cache por tenant)
    usecase/                         ← lógica de negócio
  migrations/                        ← SQL sequencial (001–013, com .down a partir da 011)
  scripts/                           ← migrate.sh (usado no CI), load/ (teste de carga 50k)
  docs/endpoints.md                  ← catálogo de rotas

web/
  src/
    api/                             ← chamadas HTTP (auth, transformers, balance, etc)
    components/                      ← componentes React reutilizáveis
    hooks/                           ← useAuth, useMe, usePermissions
    lib/                             ← permissions, format, errors, training, queryClient
    pages/                           ← dashboard, transformers, consuming-units, balance, imports,
                                       alerts, reports, billing, settings, admin, onboarding,
                                       training, help, auth
    router/                          ← rotas filtradas por permissão
    store/                           ← authStore (Zustand, token em memória), uiStore
    types/api.ts                     ← tipos TypeScript alinhados com backend
```

---

## Regras absolutas — nunca violar

### Backend (Go)
- NUNCA modificar migrations já mescladas (001–013). Novas features = nova migration numerada.
- NUNCA fazer DROP TABLE ou DELETE sem confirmação explícita.
- NUNCA armazenar token ou senha em texto plano.
- NUNCA logar dados sensíveis (tokens, senhas, dados pessoais).
- NUNCA fazer retry em operações de escrita no banco.
- SEMPRE usar transações atômicas para escritas em múltiplas tabelas.
- SEMPRE verificar limites do plano antes de criar usuário ou transformador.
- SEMPRE aplicar RLS via `SET LOCAL app.tenant_id` em cada transação.
- Erros sempre retornados — nunca silenciados.
- Logs com slog estruturado, campos em inglês.

### Frontend (TypeScript/React)
- NUNCA usar `any` — TypeScript strict mode.
- NUNCA armazenar token em localStorage/sessionStorage — apenas Zustand em memória.
- NUNCA usar `dangerouslySetInnerHTML`.
- NUNCA fazer retry automático em 401/403/429.
- SEMPRE usar DemoBadge quando dados forem fallback/mock.
- SEMPRE skeleton loader durante queries — nunca spinner global bloqueante.
- SEMPRE toast de erro genérico para o usuário, sem expor detalhes internos.
- Mutations: retry: false sempre.

---

## Convenções de código

### Go
```go
// Comentários de regras de negócio em português
// CalculaBalancoTrafo calcula conforme PRODIST M7, Seção 6.2
func CalculaBalancoTrafo(e EntradaCalculo) (ResultadoBalanco, error) {
    // ...
}

// Respostas HTTP via helpers:
request.JSON(w, http.StatusOK, data)
request.Error(w, http.StatusBadRequest, "mensagem clara em português")

// Logs estruturados:
slog.Info("alert sent", "alert_id", id, "transformer", code, "loss_pct", loss)
```

### Banco de dados
```sql
-- Toda tabela nova precisa de:
id UUID PRIMARY KEY DEFAULT gen_random_uuid()
tenant_id UUID NOT NULL REFERENCES tenants(id)
created_at TIMESTAMPTZ DEFAULT NOW()
deleted_at TIMESTAMPTZ NULL  -- soft delete

-- RLS obrigatório em toda tabela de negócio
ALTER TABLE nova_tabela ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON nova_tabela
    USING (tenant_id = current_setting('app.tenant_id')::UUID);
```

### TypeScript
```typescript
// Query keys sempre com tenantId para evitar colisão entre tenants
const keys = {
  list: (tenantId: string) => ['transformers', tenantId] as const,
  detail: (tenantId: string, id: string) => ['transformers', tenantId, id] as const,
}

// Tooltip e legendas dos gráficos sempre customizados (nunca default do Recharts)
const tooltipStyle = {
  contentStyle: {
    background: 'hsl(var(--popover))',
    border: '1px solid hsl(var(--border))',
    borderRadius: 8, fontSize: 12,
  },
}
```

---

## Papéis de usuário (RBAC)

```
SUPER_ADMIN    → Pedro — acesso total à plataforma, Painel Master (admin:access)
OWNER / ADMIN  → dono/admin da cooperativa cliente — usuários, plano, auditoria, cadastros
MANAGER        → gerente operacional — vê dashboard financeiro (R$)
ENGINEER       → engenheiro de campo — sem R$, sem edição de cadastros
VIEWER         → somente leitura
```

O dashboard financeiro (custo de perdas, receita, economia) é restrito a
SUPER_ADMIN, OWNER, ADMIN e MANAGER (permissão `financial:view`). ENGINEER e VIEWER veem apenas métricas
operacionais (%, kWh, status).

Fonte da verdade: `internal/domain/permissions.go` (servidor) e `src/lib/permissions.ts`
(web, lido de `/auth/me`). SUPER_ADMIN não pode ser atribuído dentro de um tenant.

---

## Variáveis de ambiente obrigatórias

### Backend (.env / Fly.io secrets)
```env
DATABASE_URL=postgres://...supabase.co:5432/postgres?sslmode=require
JWT_SECRET=string-aleatoria-longa-minimo-32-chars
RESEND_API_KEY=re_xxx                    # alertas + emails billing
EMAIL_FROM=alertas@voltiq.com.br
EMAIL_FROM_NAME=Voltiq
ASAAS_API_KEY=aact_xxx                   # gateway de pagamento
ASAAS_WEBHOOK_KEY=xxx                    # validação de webhooks
ASAAS_SANDBOX=false                      # true em dev, false em prod
DASHBOARD_URL=https://app.voltiq.com.br
CORS_ALLOWED_ORIGINS=https://app.voltiq.com.br
COOKIE_SAMESITE=none                     # front e API em domínios diferentes
ZAPI_INSTANCE_ID=xxx                     # alertas por WhatsApp (Z-API)
ZAPI_TOKEN=xxx
ZAPI_CLIENT_TOKEN=xxx
PORT=8080
```

Opcionais: `SCHEDULER_ENABLED`, `ALERT_WORKERS`, `TRIAL_DAYS`, `ANEEL_OPEN_DATA_URL`,
`ANEEL_TARIFF_RESOURCE_ID`, `SEED_SUPER_ADMIN_*`. Lista completa em `.env.example`.

### Frontend (`.env.production`, já commitado no `develop`)
```env
VITE_API_URL=https://voltiq-sw-server.fly.dev/api/v1
VITE_APP_ENV=production
```

---

## URLs de produção

- Backend: https://voltiq-sw-server.fly.dev
- Health: https://voltiq-sw-server.fly.dev/health
- Frontend: (deploy pendente no Cloudflare Pages)
- Banco: Supabase (dashboard em supabase.com)

---

## O que NUNCA fazer sem perguntar primeiro

1. Alterar o motor de cálculo em `internal/calc/` — qualquer mudança afeta conformidade PRODIST
2. Modificar migrations existentes (001–013)
3. Alterar a lógica de RLS ou multitenancy
4. Mudar o schema de autenticação (JWT payload, refresh token)
5. Fazer deploy em produção sem rodar testes (`go test ./...`)
6. Adicionar dependência nova sem justificativa no AGENTS.md

---

## Fluxo de trabalho com Claude Code

1. Leia este CLAUDE.md primeiro
2. Se a tarefa envolve banco → leia migrations existentes antes
3. Se a tarefa envolve cálculo PRODIST → leia `internal/calc/prodist_m7.go`
4. Se a tarefa envolve billing → leia `internal/usecase/billing_usecase.go`
5. Implemente seguindo as convenções acima
6. Gere testes junto com o código (especialmente para `internal/calc/`)
7. Nunca commite direto na `master` (server) nem na `main`/`develop` (web) — use branch de feature

---

## Referências importantes

- PRODIST Módulo 7 (ANEEL): metodologia de cálculo de perdas
- `docs/endpoints.md` (voltiq-server): catálogo de rotas
- `SDD/` (no meta-repo voltiq-sw): especificação técnica do produto
- `SDD/04-DESIGN-DETALHADO/`: modelo de dados, módulos, fluxos e API
- `SDD/05-SEGURANCA/`: autenticação, autorização e controles de segurança
- `SDD/08-ANEXOS/glossario.md`: termos do domínio elétrico
- `SDD/09-MODULO-GD/`: spec do Módulo GD Solar (Fase 2)
- Papéis e permissões: `internal/domain/permissions.go` (o SDD só descreve 3 papéis)
- Billing e onboarding: `internal/usecase/billing_usecase.go`, `signup_usecase.go` e
  migrações 007–011
