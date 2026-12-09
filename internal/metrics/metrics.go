package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	SignalsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ecopytick_signals_total",
		Help: "总信号数（按事件类型）",
	}, []string{"event"})

	SignalLatency = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "ecopytick_signal_latency_ms",
		Help:    "信号端到端延迟（毫秒）",
		Buckets: prometheus.DefBuckets,
	})

	ExecutionsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "ecopytick_executions_total",
		Help: "执行回报数（按状态）",
	}, []string{"status"})

	ExecutionsFailed = promauto.NewCounter(prometheus.CounterOpts{
		Name: "ecopytick_executions_failed",
		Help: "执行失败数",
	})

	SlavesOnline = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "ecopytick_slaves_online",
		Help: "在线 Slave 数",
	})

	RedisLag = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "ecopytick_redis_lag",
		Help: "Redis 消费延迟（秒，可选）",
	})
)
