package obs

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

const (
	labelService = "service"
	labelOp      = "op"
	labelDep     = "dep"
	labelResult  = "result"
	labelReason  = "reason"
)

// Metrics — все счётчики/гистограммы сервиса в одном месте.
// Создаётся через NewMetrics и регистрируется в свой Registry,
// чтобы тесты не мешались и не было глобального состояния.
type Metrics struct {
	service string

	// OpTotal: service, op, result(ok|error), reason
	// Основа для Traffic (rate) и Errors (share).
	OpTotal *prometheus.CounterVec

	// OpDuration: service, op
	// Основа для Latency (histogram/summary).
	OpDuration *prometheus.HistogramVec

	// DepCall/DepDur: dep(billing|telegram|loms|...), result
	// Наблюдение за внешними зависимостями.
	DepCall *prometheus.CounterVec
	DepDur  *prometheus.HistogramVec

	// OutboxLag: возраст самой старой pending-записи в секундах.
	// Один из сигналов Saturation для асинхронной части LOMS.
	OutboxLag prometheus.Gauge

	// InboxPending: число неотправленных сообщений в inbox.
	// Сигнал Saturation для асинхронной части Notifier.
	InboxPending prometheus.Gauge

	// Registry — отдельный, чтобы в тестах не засорять глобальный.
	Registry *prometheus.Registry
}

// NewMetrics создаёт набор метрик. service подставляется как лейбл по умолчанию
// в NewConstMetric при необходимости; здесь — просто сохраняется для удобной
// инициализации других пакетов.
func NewMetrics(service string) *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector()) // горуты, память, GC — бесплатно
	reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

	labels := prometheus.Labels{labelService: service}

	opTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "app_operations_total",
		Help: "Total number of operations by result and reason.",
	}, []string{labelService, labelOp, labelResult, labelReason})

	opDuration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "app_operation_duration_seconds",
		Help:    "Duration of operations in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{labelService, labelOp})

	depCall := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "app_dependency_calls_total",
		Help: "Calls to external dependencies.",
	}, []string{labelService, labelDep, labelResult, labelReason})

	depDur := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "app_dependency_duration_seconds",
		Help:    "Duration of calls to external dependencies.",
		Buckets: prometheus.DefBuckets,
	}, []string{labelService, labelDep})

	outboxLag := prometheus.NewGauge(prometheus.GaugeOpts{
		Name:        "app_outbox_lag_seconds",
		Help:        "Age of the oldest pending outbox row.",
		ConstLabels: labels,
	})

	inboxPending := prometheus.NewGauge(prometheus.GaugeOpts{
		Name:        "app_inbox_pending",
		Help:        "Number of pending inbox rows.",
		ConstLabels: labels,
	})

	reg.MustRegister(opTotal, opDuration, depCall, depDur, outboxLag, inboxPending)

	return &Metrics{
		service:      service,
		OpTotal:      opTotal,
		OpDuration:   opDuration,
		DepCall:      depCall,
		DepDur:       depDur,
		OutboxLag:    outboxLag,
		InboxPending: inboxPending,
		Registry:     reg,
	}
}

// ObserveOp — одна точка входа для фиксации операции.
// result — "ok" или "error", reason — конкретная причина (или "" для ok).
//
// Пример:
//
//	m.ObserveOp("cart.checkout", "ok", "")
//	m.ObserveOp("loms.order.create", "error", "insufficient_stock")
func (m *Metrics) ObserveOp(op, result, reason string, seconds float64) {
	m.OpTotal.WithLabelValues(m.service, op, result, reason).Inc()
	m.OpDuration.WithLabelValues(m.service, op).Observe(seconds)
}

// ObserveDep — вызов внешней зависимости.
// Пример:
//
//	m.ObserveDep("billing", "ok", "", 0.012)
//	m.ObserveDep("telegram", "error", "unavailable", 0.0)
func (m *Metrics) ObserveDep(dep, result, reason string, seconds float64) {
	m.DepCall.WithLabelValues(m.service, dep, result, reason).Inc()
	m.DepDur.WithLabelValues(m.service, dep).Observe(seconds)
}
