package obs

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/pprof"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Server — внутренний HTTP, который не проксируется через gateway и не торчит наружу.
// Prometheus и pprof-клиент обращаются к нему по docker-сети.
type Server struct {
	srv  *http.Server
	addr string
}

// NewServer создаёт сервер с тремя эндпоинтами:
//   - GET /metrics  — Prometheus scrape
//   - GET /healthz  — всегда 200, для liveness-проб
//   - /debug/pprof/* — стандартные профили Go
func NewServer(addr string, metrics *Metrics) *Server {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(metrics.Registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	return &Server{
		srv:  &http.Server{Addr: addr, Handler: mux},
		addr: addr,
	}
}

// Addr возвращает реальный адрес, на котором слушает сервер.
// Полезно в тестах, где слушаем на ":0".
func (s *Server) Addr() string { return s.addr }

// Start запускает сервер в горутине и возвращает функцию для его остановки.
// Start сам по себе не возвращает ошибку: если адрес занят, ошибка вернётся
// из goroutine через Shutdown. Это упрощение — для учебного стенда достаточно.
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	s.addr = ln.Addr().String()
	go func() {
		_ = s.srv.Serve(ln)
	}()
	return nil
}

// Shutdown корректно останавливает сервер.
func (s *Server) Shutdown(ctx context.Context) error {
	err := s.srv.Shutdown(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}
