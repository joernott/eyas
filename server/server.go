// Package server implements the eyas web server and its JSON API.
package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/rs/zerolog/log"
)

// DefaultMaxBodyBytes limits the size of encryption requests.
const DefaultMaxBodyBytes = 10 << 20

// Config holds the server settings.
type Config struct {
	Listen       string // address to listen on, e.g. ":8443"
	TLS          bool   // serve https using CertFile and KeyFile
	CertFile     string
	KeyFile      string
	KeyDir       string // directory with one sub directory per PKCS7 key
	Version      string // shown in the UI and returned by /api/version
	MaxBodyBytes int64  // request size limit, DefaultMaxBodyBytes if 0
}

// Server is the eyas web server.
type Server struct {
	cfg    Config
	keys   KeyStore
	static fs.FS
}

// New creates a server serving the frontend from static.
func New(cfg Config, static fs.FS) (*Server, error) {
	st, err := os.Stat(cfg.KeyDir)
	if err != nil {
		return nil, fmt.Errorf("key directory: %w", err)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("key directory %s is not a directory", cfg.KeyDir)
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}
	return &Server{cfg: cfg, keys: KeyStore{Dir: cfg.KeyDir}, static: static}, nil
}

// Handler returns the HTTP handler with all routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/keys", s.handleKeys)
	mux.HandleFunc("GET /api/version", s.handleVersion)
	mux.HandleFunc("POST /api/encrypt/single", s.handleEncryptSingle)
	mux.HandleFunc("POST /api/encrypt/yaml", s.handleEncryptYAML)
	mux.HandleFunc("POST /api/encrypt/csv", s.handleEncryptCSV)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	apiNotFound := func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "ERR00005", "Unknown API endpoint "+r.Method+" "+r.URL.Path, nil)
	}
	mux.HandleFunc("GET /api/", apiNotFound)
	mux.HandleFunc("POST /api/", apiNotFound)
	mux.Handle("GET /", http.FileServerFS(s.static))
	return logRequests(securityHeaders(mux))
}

// Run serves until ctx is cancelled, then shuts down gracefully.
func (s *Server) Run(ctx context.Context) error {
	srv := &http.Server{
		Addr:              s.cfg.Listen,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      5 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	log.Info().Str("listen", s.cfg.Listen).Bool("ssl", s.cfg.TLS).Str("keydir", s.cfg.KeyDir).
		Str("version", s.cfg.Version).Msg("Starting server")

	errc := make(chan error, 1)
	go func() {
		if s.cfg.TLS {
			errc <- srv.ListenAndServeTLS(s.cfg.CertFile, s.cfg.KeyFile)
		} else {
			errc <- srv.ListenAndServe()
		}
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		log.Info().Msg("Shutting down server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
		if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == "/api" || len(r.URL.Path) > 5 && r.URL.Path[:5] == "/api/" {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Debug().Str("id", "DBG00002").Str("method", r.Method).Str("path", r.URL.Path).
			Int("status", rec.status).Str("remote", r.RemoteAddr).Dur("duration", time.Since(start)).Msg("Request")
	})
}
