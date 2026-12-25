Сразу зафиксирую главную мысль, которую повторю ещё несколько раз:

> **Мы ничего не переписываем. Мы только «подсвечиваем» существующий код.** JWT, ownership, идемпотентность, sequence-порядок, две реплики, бизнес-payload из 5 полей и ключ дедупликации — неприкосновенны. Observability — это тонкий слой сверху: логи, метрики, спаны + одна nullable-колонка в двух таблицах. Всё.

---

## 0. Карта требований: что именно проверяет преподаватель

Чтобы ничего не потерять, держи таблицу «требование → где закрываем». Это твой чек-лист самопроверки перед сдачей.

| Требование TASK | Где закрываем |
|---|---|
| Структурированные логи 3 сервисов в одном месте; время/уровень/сервис/реплика/операция/результат/причина | Фаза 1–2: `slog` JSON + Promtail → Loki → Grafana |
| Трейс одного checkout: Cart → LOMS → резерв → outbox → Kafka → inbox → Telegram, с длительностями и результатом | Фаза 3: бизнес-спаны + `otelgrpc` + traceparent |
| Асинхронность и traceparent; обратная совместимость (нет/битый контекст → не ломаем) | Фаза 3: traceparent в **headers Kafka** и в **nullable-колонках** outbox/inbox |
| Оплата — отдельный запрос; найти её по заказу; повторная оплата и «общий трейс» | Фаза 3: `order_id` на всех спанах/логах + объяснение в видео |
| Стратегия семплирования (`WithSampler`) + рассуждение про 10 000 RPS | Фаза 2: `ParentBased(TraceIDRatioBased(...))` + текст в видео |
| Безопасность телеметрии (без JWT, паролей, тел, PII, токена бота) | Фаза 1: правила логирования + ревью атрибутов |
| Дашборд дежурного, 4 golden signals | Фаза 4: Grafana JSON как код |
| Сценарий нагрузки: менеджер готовит товар, токены, чаты, checkout→pay/cancel, новые request_id, интенсивность/длительность/ошибки | Фаза 4: k6-скрипт |
| Инцидент: сбой чата Алисы → paid, но доставка падает → Боб доходит → восстановление → awaiting_payment, затем paid, без повторной оплаты | Фаза 4: incident-скрипт + симулятор :8094 |
| pprof под той же нагрузкой: top/flame graph, flat/cum или alloc_space/inuse_space, вывод | Фаза 5 |
| Видео ≤7 мин, ссылка + таймкоды в PR | Фаза 6 |
| Сохранить JWT/ownership/идемпотентность/sequence/две реплики | Не трогаем интерсепторы и логику; `task test` зелёный |

---

## 1. Архитектура решения (выбираю самый простой рабочий стек)

TASK разрешает любой стек. Я выбираю то, что **проще всего запустить и показать**, без лишнего:

```
Cart / LOMS(×2) / Notifier
   │  slog JSON → stdout ──────────────► Promtail ─► Loki ─► Grafana (логи)
   │  OTLP gRPC :4317 ─────────────────► Jaeger all-in-one ─► Grafana/ Jaeger UI (трейсы)
   │  GET /metrics :9100 ──────────────► Prometheus ─► Grafana (метрики)
   └  GET /debug/pprof/* :9100 (внутренний порт, НЕ через gateway)
```

Почему так (это же скажешь в видео):
- **slog** — стандартная библиотека, ноль зависимостей, JSON из коробки. Zap не нужен.
- **Jaeger all-in-one** сам принимает OTLP — отдельный OTel Collector не нужен (меньше контейнеров = меньше боли).
- **Promtail** вместо Alloy — один маленький YAML, читает docker-логи. (Alloy тоже можно, но конфиг длиннее; для лабы Promtail достаточно.)
- **prometheus/client_golang** напрямую для метрик — проще, чем OTel Metrics + экспортёр. Трейсы через OTel, метрики через Prometheus — это нормально и часто встречается.
- **pprof** — `net/http/pprof` на том же внутреннем порту, что и `/metrics`.

**Ключевое архитектурное решение про traceparent** (повторяю, потому что это сердце лабы):
- traceparent **никогда** не кладём в бизнес-payload Kafka (твои 5 полей `event_id, user_id, order_id, sequence, status` — закон) и **никогда** не включаем в сравнение при дедупликации;
- в Kafka он живёт в **headers** (`kafka.Message.Headers`);
- в БД — в **отдельной nullable-колонке** `traceparent TEXT NULL` в `outbox` и `inbox`;
- передаём его внутри процесса **через `context.Context`** (стандартный OTel-способ), поэтому **сигнатуры портов не меняем** и существующие тесты не ломаем.

---

## 2. Новые и изменяемые файлы (полная карта)

```
pkg/obs/                      НОВЫЙ пакет (общий, как pkg/authn)
  logger.go                   slog JSON + service/replica + trace_id/span_id из ctx
  tracing.go                  InitTracer: OTLP→Jaeger, WithSampler, Shutdown
  metrics.go                  Prometheus: операции, outbox, доставка, зависимости
  server.go                   внутренний HTTP: /metrics + /debug/pprof + /healthz
  kafka.go                    carrier для kafka-go headers (Get/Set/Keys)
  *_test.go                   юнит-тесты на carrier, битый traceparent, logger

cart/internal/config/config.go        + поля Obs (порт, OTLP endpoint, replica, sample ratio)
cart/internal/app/app.go              + инициализация obs, stats handler, /metrics сервер
cart/internal/controller/cart/cart.go + span checkout, метрика, лог с order_id
cart/internal/adapter/loms/grpc/client.go + otelgrpc client handler

loms/internal/config/config.go        + Obs
loms/internal/app/app.go              + obs, stats handler
loms/internal/controller/order/order.go + спаны create/pay/cancel, order_id, replay-флаг
loms/internal/repository/outbox/postgres.go + запись traceparent из ctx
loms/internal/repository/stocks/postgres.go + короткий span «reserve» (чтобы резерв был виден)
loms/internal/worker/outbox.go        + span publish (parent из outbox.traceparent)
loms/internal/adapter/kafka/publisher.go + Inject в Headers
loms/internal/entity/outbox.go        + поле Traceparent
loms/migrations/00005_outbox_traceparent.sql   НОВАЯ

notifier/internal/config/config.go    + Obs
notifier/internal/app/app.go, intake.go + obs, stats handler
notifier/internal/adapter/kafka/consumer.go + Extract из Headers → ctx
notifier/internal/repository/inbox/postgres.go + запись traceparent из ctx
notifier/internal/worker/inbox.go     + span попытки доставки (parent из inbox.traceparent)
notifier/internal/adapter/telegram/client.go + span HTTP, атрибут результата (БЕЗ токена!)
notifier/internal/entity/inbox.go     + поле Traceparent
notifier/migrations/00005_inbox_traceparent.sql  НОВАЯ

ops/                          НОВЫЙ каталог (весь стенд как код)
  compose.yaml                overlay: jaeger, prometheus, loki, promtail, grafana + env сервисам
  prometheus.yml              scrape-конфиг (включая ОБЕ реплики LOMS)
  promtail.yml                docker_sd → Loki
  grafana/provisioning/...    datasources + dashboard.json
  scripts/tokens.ps1          получение токенов из Keycloak
  scripts/incident.ps1        сценарий ночного инцидента
  load/k6.js                  нагрузочный сценарий
  README.md                   runbook: как всё запустить и повторить
```

**Не трогаем вообще:** все `.proto`, `pkg/generated`, gateway, billing, симулятор, интерсепторы auth/validation/policy, ключи дедупликации, логику sequence, `integration-tests/*`.

---

## 3. Фазы реализации

### Фаза 0 — подготовка (30 мин)
1. Ветка `observability` от `security` (как договорились), `task update hw=observability`, `task generate`.
2. Прочитай базовый `docker-compose.yml` и `config.go` каждого сервиса — выпиши **точные имена env-переменных** (DSN, адреса Kafka, порт gateway, Keycloak). Они понадобятся для overlay и скриптов.
3. Запусти `task lint` и `task test-unit` — зафиксируй «зелёную базу».
4. Подними базовый стенд, убедись, что две реплики LOMS живы и симулятор на `:8094`.

**DoD:** базовый стенд работает, тесты зелёные, имена env выписаны.

### Фаза 1 — общий пакет `pkg/obs` (2–3 часа)

Это фундамент. Пиши маленькими файлами, каждый — одна ответственность.

**`logger.go`** — JSON-логгер с полями `service`, `replica` и авто-подстановкой `trace_id`/`span_id` из контекста:

```go
func NewLogger(service, replica string, level slog.Level) *slog.Logger {
    h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
    return slog.New(&ctxHandler{Handler: h}).With("service", service, "replica", replica)
}

type ctxHandler struct{ slog.Handler }

func (h *ctxHandler) Handle(ctx context.Context, r slog.Record) error {
    if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
        r.AddAttrs(slog.String("trace_id", sc.TraceID().String()),
                   slog.String("span_id", sc.SpanID().String()))
    }
    return h.Handler.Handle(ctx, r)
}
// WithGroup/WithAttrs — пробрось обёртку (3 строки каждая).
```

Дальше в сервисах используешь `logger.InfoContext(ctx, "checkout done", "op", "cart.checkout", "result", "ok", "order_id", id)`. Поля `time`, `level` JSONHandler добавляет сам. **Причина отказа** — поле `reason` (например, `telegram_unavailable`, `insufficient_stock`, `unauthenticated`).

**Правила безопасности логирования** (проговори в видео): никогда не логируем заголовок `Authorization`, JWT, пароль, тело запроса целиком, всю gRPC-metadata, токен бота, email/имена. Допустимые идентификаторы для расследования: `order_id`, `event_id`, `chat_id` тестового чата, `trace_id`. `user_id` не логируем как PII — для инцидента нам хватает order_id и chat_id.

**`tracing.go`**:

```go
func InitTracer(ctx context.Context, service, replica, otlpEndpoint string, ratio float64) (func(context.Context) error, error) {
    exp, err := otlptracegrpc.New(ctx, otlptracegrpc.WithEndpoint(otlpEndpoint), otlptracegrpc.WithInsecure())
    // ...
    tp := sdktrace.NewTracerProvider(
        sdktrace.WithBatcher(exp, sdktrace.WithBatchTimeout(2*time.Second)),
        sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL,
            semconv.ServiceName(service), semconv.ServiceInstanceID(replica))),
        sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
    )
    otel.SetTracerProvider(tp)
    otel.SetTextMapPropagator(propagation.TraceContext{}) // W3C traceparent
    return tp.Shutdown, nil
}
```

`ParentBased` — значит: если родитель уже решил «сэмплировать», дети соглашаются; корневые решения принимает `TraceIDRatioBased`. На стенде `ratio=1.0` (собираем всё). Про 10 000 RPS расскажешь в видео (см. §6). **Обязательно вызывай `Shutdown` при выходе** — иначе последние спаны не успеют улететь в Jaeger, и на видео будет пусто.

**`metrics.go`** — компактный набор (не плоди лишнего):

```go
type Metrics struct {
    OpTotal    *prometheus.CounterVec   // service, op, result(ok|error), reason
    OpDuration *prometheus.HistogramVec // service, op
    OutboxPub  *prometheus.CounterVec   // result
    OutboxLag  prometheus.Gauge         // возраст самой старой pending-записи, сек
    Attempts   *prometheus.CounterVec   // result(ok|error), reason
    Delivered  prometheus.Counter       // реальные успешные доставки
    DepCall    *prometheus.CounterVec   // dep(billing|telegram|loms), result
    DepDur     *prometheus.HistogramVec // dep
}
```

Плюс `collectors.NewGoCollector()` (горуты, память, GC — это сигнал saturation). Метрики операций дают сразу traffic (rate), errors (result=error) и latency (histogram) — три из четырёх golden signals; saturation — outbox lag + go-метрики.

**`server.go`** — внутренний HTTP на `:9100`: `/metrics` (promhttp), `/debug/pprof/*` (import `_ "net/http/pprof"`), `/healthz`. Порт **не публикуем наружу и не проксируем через gateway** — Prometheus ходит по docker-сети, профили снимаем через `docker exec`/внутреннюю сеть.

**`kafka.go`** — carrier (единственное «хитрое» место, разберём в §4).

**Тесты фазы 1:** carrier Get/Set/Keys; Inject→Extract round-trip; битый/пустой traceparent → Extract не паникует и возвращает невалидный контекст; ctxHandler добавляет trace_id.

**DoD:** `pkg/obs` собирается, `task lint` зелёный, юнит-тесты проходят.

### Фаза 2 — подключение к сервисам + первый свет (2–3 часа)

В каждом из трёх сервисов:
1. `config.go`: добавь блок `Obs{Port, OTLPEndpoint, Replica, SampleRatio}` с дефолтами (`9100`, `jaeger:4317`, `1.0`). Имя сервиса — константой в коде, реплику — из env `REPLICA`.
2. `app.go`: при старте — `obs.NewLogger`, `obs.InitTracer` (сохрани shutdown и вызови при остановке), `obs.NewMetrics`, запусти `obs.Server`. В gRPC-сервер добавь **stats handler** (не интерсептор!):

```go
grpc.NewServer(
    grpc.StatsHandler(otelgrpc.NewServerHandler(
        otelgrpc.WithFilter(func(r *stats.RPCTagInfo) bool {
            return !strings.HasPrefix(r.FullMethodName, "/grpc.health.v1.Health/")
        }),
    )),
    grpc.ChainUnaryInterceptor(/* твои существующие auth/validation/policy — БЕЗ изменений */),
)
```

Почему stats handler, а не интерсептор: он **не вмешивается в цепочку интерсепторов** (JWT/validation/policy остаются нетронутыми — это требование!) и сам пробрасывает контекст через gRPC-metadata. Фильтр health-check нужен, чтобы readiness-пробы не замусоривали Jaeger.

3. В gRPC-клиенты (cart→loms, loms→billing/notifier) добавь `grpc.WithStatsHandler(otelgrpc.NewClientHandler())`.
4. `ops/compose.yaml`: добавь jaeger, prometheus, loki, promtail, grafana; сервисам пробрось `REPLICA` (для двух LOMS — `loms-1`/`loms-2`), `OTEL_EXPORTER_OTLP_ENDPOINT=jaeger:4317`, `OBS_PORT=9100`. Prometheus скрейпит **обе** реплики LOMS.

Запусти: `docker compose -p shop-demo -f docker-compose.yml -f ops/compose.yaml up -d --build`. Сделай один checkout через gateway — и увидишь первый трейс в Jaeger (Cart→LOMS) и первые JSON-логи в Loki. 🎉

**DoD:** в Jaeger виден gRPC-трейс checkout; в Grafana Explore видны логи с `service`, `replica`, `trace_id`; `/metrics` отвечает; `task test-unit` зелёный.

### Фаза 3 — бизнес-спаны и асинхронная цепочка (3–4 часа, сердце лабы)

Добавляем спаны так, чтобы один checkout рисовал完整ную картину. Схема дерева спана:

```
cart.checkout                      (Cart, старт трейса)
└─ rpc Cart→LOMS                   (otelgrpc, автоматически)
   └─ loms.order.create            (LOMS)
      ├─ loms.stocks.reserve       (короткий span в repo stocks)
      └─ loms.outbox.insert        (span в repo outbox, в той же транзакции)
... асинхронно, тот же trace_id ...
loms.outbox.publish                (воркер, parent = traceparent из outbox-строки)
└─ notifier.inbox.accept           (consumer, parent = traceparent из Kafka headers)
... асинхронно ...
notifier.telegram.send             (воркер доставки, parent = traceparent из inbox-строки)
```

Шаги:
1. **Миграции** `00005_outbox_traceparent.sql` и `00005_inbox_traceparent.sql`: `ALTER TABLE ... ADD COLUMN traceparent TEXT NULL`. Старые строки с NULL живут как жили. В entity добавь поле `Traceparent string`, в SQL-запросы — колонку. **Ключ дедупликации и сравнение payload не трогаем** — traceparent не участвует в проверке конфликта.
2. **Запись traceparent при вставке** (outbox и inbox): внутри репозитория, где уже есть активный span в ctx:

```go
carrier := propagation.MapCarrier{}
otel.GetTextMapPropagator().Inject(ctx, carrier)
event.Traceparent = carrier["traceparent"] // может быть "" — это ок
```

Поскольку consumer перед вызовом acceptor уже положил контекст в ctx (шаг 4), **сигнатуру порта `AcceptOrderStatusChanged` менять не нужно** — тесты целы.

3. **Публикация** (`worker/outbox.go` + `publisher.go`): воркер достаёт строку, стартует span с родителем из сохранённого traceparent, publisher кладёт контекст в **headers**:

```go
ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier{"traceparent": ev.Traceparent})
ctx, span := tracer.Start(ctx, "loms.outbox.publish")
// ...
otel.GetTextMapPropagator().Inject(ctx, obs.KafkaCarrier{Headers: &msg.Headers})
```

4. **Приём** (`consumer.go`): извлекаем из headers, стартуем span, дальше всё идёт через ctx:

```go
ctx = otel.GetTextMapPropagator().Extract(ctx, obs.KafkaCarrier{Headers: &msg.Headers})
ctx, span := tracer.Start(ctx, "notifier.inbox.accept")
```

5. **Доставка** (`worker/inbox.go` + `telegram/client.go`): воркер читает inbox-строку, Extract из `inbox.Traceparent`, span `notifier.telegram.send` с атрибутами `chat_id`, `attempt`, `result`, `reason`. Telegram-клиент — короткий HTTP-span; **атрибут `http.url` не пишем целиком** (там токен бота!) — только operation и статус.

**Обратная совместимость — три правила** (проговори в видео):
- traceparent пуст/битый → `Extract` просто вернёт контекст без span → начнётся **новый корневой трейс**, сообщение обработается как раньше;
- бизнес-payload не меняется → дедупликация работает идентично;
- повторное сообщение с другим traceparent → строка в inbox уже есть, дубль распознаётся по `event_id`, traceparent игнорируется → **конфликта нет**.

**Оплата и повторная оплата:** на спаны `loms.order.pay` вешаем `order_id`. Повтор с тем же `request_id` → идемпотентный ответ, **нового вызова Billing нет**, в логе `result=ok, replay=true`. Поиск оплаты по заказу — в Jaeger по тегу `order_id=...` и в Loki по `order_id`. (Подробнее — §6.)

**DoD:** один checkout даёт完整ный трейс до Telegram; сообщение без traceparent обрабатывается и не ломает дедуп; `task test` (включая интеграционные) зелёный.

### Фаза 4 — стенд, скрипты, дашборд (3–4 часа)

1. **`ops/` доводим до ума**: Prometheus scrape (обе реплики LOMS!), Promtail docker_sd, Grafana datasources (Loki, Jaeger, Prometheus) + **dashboard JSON как код**.
2. **Дашборд дежурного** (4 golden signals): RPS по операциям; доля ошибок `result=error`; p95 длительности checkout/pay/delivery; outbox lag + inbox pending + горуты/память. Отдельная панель «попытки vs реальные доставки» (`Attempts` vs `Delivered`) — это прямо про историю Алисы.
3. **`scripts/tokens.ps1`** — password grant из Keycloak (возьми client_id/users из `realm.json` и `integration-tests/auth_test.go`): токены менеджера, Алисы, Боба.
4. **`load/k6.js`**: setup — менеджер создаёт товар и остаток; VU — `add → checkout (новый request_id = uuidv4) → pay|cancel`, разные тестовые чаты, проверки ответов. Исполнитель `constant-arrival-rate`: например **5 покупок/сек × 2 мин** (это ~20–25 RPS на gateway), порог ошибок <1%. В отчёте укажи интенсивность, длительность и фактическую долю ошибок. Нагрузка из 401 не считается — токены свежие!
5. **`scripts/incident.ps1`** — точный сценарий TASK:
   - `/rules` для чата Алисы → `fail`;
   - Алиса: checkout → pay → проверяем `paid`, `/attempts` показывают ошибки;
   - Боб: checkout → pay → `/messages` показывает доставку;
   - `/rules` → `ok`;
   - **без повторной оплаты** ждём у Алисы сначала `awaiting_payment`, потом `paid` (poll `/messages` с таймаутом);
   - сверяем `/attempts` и `/messages`.

**DoD:** сценарий воспроизводится одной командой; дашборд показывает инцидент; нагрузка даёт <1% ошибок.

### Фаза 5 — pprof (1–2 часа)

Под **той же** k6-нагрузкой сними профиль Cart (вопрос: «На что Cart тратит CPU при checkout?»):

```powershell
docker compose -p shop-demo exec cart wget -qO- "http://localhost:9100/debug/pprof/profile?seconds=30" > cpu.pprof
go tool pprof -top cpu.pprof
go tool pprof -http=:8081 cpu.pprof   # flame graph
```

Разбери конкретный стек с числами, объясни **flat** (время в самой функции) vs **cum** (время с учётом вызванных). Для памяти — `alloc_space` (всего выделено за время) vs `inuse_space` (живые объекты сейчас). Честный вывод: если CPU уходит в protobuf/json/gRPC, а ожидание сети почти не тратит CPU — так и скажи, это валидный результат (TASK прямо это допускает).

**DoD:** есть `top` + flame graph + вывод с числами.

### Фаза 6 — видео и PR (1–2 часа)

Видео ≤7 минут, ссылка + таймкоды в PR. Примерный тайминг:

| Время | Что показываешь |
|---|---|
| 0:00–0:30 | Проблема Алисы и схема цепочки |
| 0:30–1:30 | Инцидент вживую: fail у Алисы, paid, ошибки доставки; Боб доходит |
| 1:30–2:15 | Восстановление: awaiting_payment → paid без повторной оплаты; attempts vs messages |
| 2:15–3:30 | Loki: поиск по order_id, таймлайн попыток; переход по trace_id в Jaeger |
| 3:30–4:30 | Jaeger:完整ный трейс checkout→…→Telegram, длительности, результат попытки |
| 4:30–5:15 | Оплата по order_id; повторная оплата (replay, без нового Billing); семплирование и 10k RPS |
| 5:15–6:00 | Дашборд: 4 golden signals, outbox lag, попытки vs доставки |
| 6:00–6:50 | pprof: flame graph, flat/cum, вывод |
| 6:50–7:00 | Итог: какие наблюдения исключили остальные версии |

---

## 4. Три ключевых паттерна (разберём подробно)

### 4.1. Carrier для Kafka headers

kafka-go хранит headers как `[]kafka.Header`. OTel-пропагатору нужен интерфейс `Get/Set/Keys`:

```go
type KafkaCarrier struct{ Headers *[]kafka.Header }

func (c KafkaCarrier) Get(key string) string {
    for _, h := range *c.Headers {
        if strings.EqualFold(h.Key, key) { return string(h.Value) }
    }
    return ""
}
func (c KafkaCarrier) Set(key, value string) {
    *c.Headers = append(*c.Headers, kafka.Header{Key: key, Value: []byte(value)})
}
func (c KafkaCarrier) Keys() []string {
    keys := make([]string, 0, len(*c.Headers))
    for _, h := range *c.Headers { keys = append(keys, h.Key) }
    return keys
}
```

`Inject` кладёт `traceparent` в headers, `Extract` читает. Payload не трогаем. ✅

### 4.2. Терпимость к отсутствующему/битому контексту

`propagation.TraceContext{}.Extract` при пустом или повреждённом traceparent **не возвращает ошибку** — он просто оставляет контекст без валидного span. Тогда `tracer.Start(ctx, ...)` создаёт новый корневой трейс. То есть обратная совместимость получается «бесплатно», главное — **не падать и не считать это ошибкой обработки**. Покрой это юнит-тестом: сообщение без headers и с `traceparent: "garbage"` должно обработаться и закоммититься.

### 4.3. Логгер с trace_id

`ctxHandler` (§3, фаза 1) сам вытаскивает `trace_id`/`span_id` из ctx. Поэтому в Loki ты ищешь по `order_id`, находишь лог, берёшь `trace_id` — и одним кликом (Grafana datasource correlation) попадаешь в Jaeger. Это и есть «следы, по которым можно пройти».

---

## 5. Чего НЕ делаем (анти-overengineering) и риски

**Не делаем:** отдельный OTel Collector; OTel Metrics (берём prometheus напрямую); смену сигнатур портов; traceparent в orders-таблице и Span Links (достаточно order_id-корреляции); tail sampling; изменения proto/gateway/billing; новые бизнес-фичи.

| Риск | Как избегаем |
|---|---|
| Сломать дедупликацию | traceparent — отдельная колонка, не в payload, не в сравнении конфликта |
| Сломать sequence-порядок | воркеры и ORDER BY sequence не трогаем, только добавляем спаны |
| Сломать JWT/ownership | интерсепторы не трогаем; otelgrpc — через StatsHandler, отдельно |
| Утечка токена бота в телеметрию | не пишем полный URL Telegram, не логируем Authorization/metadata |
| Пустой Jaeger на видео | Shutdown/flush при выходе; batch timeout 2s; стенд прогрет |
| Health-check замусоривает трейсы | фильтр в otelgrpc |
| Prometheus не видит вторую реплику | scrape обеих в prometheus.yml |
| Нагрузка из 401 | свежие токены в k6, проверки ответов |

---

## 6. Что сказать в видео про оплату и семплирование (готовые формулировки)

**Оплата и повторная оплата.** «Оплата — отдельный HTTP-запрос, поэтому это отдельный трейс. Я нахожу его по тому же `order_id`: он есть и на спанах, и в логах. Повторная оплата с тем же `request_id` идемпотентна — сервис возвращает прежний результат и **не вызывает Billing повторно**; в логе это `result=ok, replay=true`. Привязка к общему случаю — через `order_id`, который объединяет checkout, оплату, повтор и все доставки в один таймлайн в Loki. Физически связывать трейсы Span Link'ами не требуется — корреляции по order_id достаточно для расследования.»

**Семплирование.** «Использую `ParentBased(TraceIDRatioBased(ratio))`. На учебном стенде `ratio=1.0` — собираю все трейсы, чтобы расследование было полным. Если магазин вырастет до 10 000 RPS, хранить всё дорого: я снижу ratio до 1–5% для успешных запросов. Но ошибки важно видеть всегда, поэтому на проде я бы добавил tail sampling (сохранять трейсы с ошибками/высокой латентностью) или отдельный always-on маршрут для ошибок. `ParentBased` гарантирует, что асинхронные дети наследуют решение родителя, и цепочка не рвётся.»

---

## 7. Финальный чек-лист приёмки

- [ ] `task lint` зелёный во всех модулях
- [ ] `task test-unit` и `task test` (интеграционные) зелёные
- [ ] Один checkout = один трейс Cart→LOMS→reserve→outbox→Kafka→inbox→Telegram с длительностями
- [ ] Сообщение без/с битым traceparent обрабатывается, дедуп не ломается
- [ ] Оплата находится по order_id; повтор — replay без нового Billing
- [ ] В логах есть time/level/service/replica/op/result/reason; нет JWT/паролей/тел/токена бота
- [ ] Дашборд: 4 golden signals + попытки vs доставки + outbox lag
- [ ] Инцидент-скрипт воспроизводится; у Алисы awaiting_payment→paid без повторной оплаты
- [ ] Нагрузка: указаны интенсивность/длительность/доля ошибок (<1%)
- [ ] pprof: top + flame graph + вывод с числами
- [ ] Видео ≤7 мин, ссылка и таймкоды в PR

---

Итого ещё раз, чтобы закрепилось: **мы не переписываем бизнес-логику, а добавляем тонкий слой наблюдаемости** — общий `pkg/obs`, спаны поверх существующих операций, traceparent в headers Kafka и nullable-колонках, и стенд в `ops/`. Это ровно тот объём, который закрывает все пункты TASK, и ничего лишнего.
