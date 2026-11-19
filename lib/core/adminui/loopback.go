package adminui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"
)

func Start(ctx context.Context, logger *slog.Logger, handler func(string) http.Handler) (string, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	host := listener.Addr().String()
	server := &http.Server{
		Handler: handler(host), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	go func() {
		defer stop()
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			logger.Error("serve local editor", "error", err)
		}
	}()
	return "http://" + host + "/", nil
}

func Protect(host string, next http.Handler) http.Handler {
	handler := http.NewCrossOriginProtection().Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Host != host {
			http.Error(w, "invalid Host", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		handler.ServeHTTP(w, req)
	})
}

func WriteJSON(w http.ResponseWriter, logger *slog.Logger, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		logger.Error("write local editor response", "error", err)
	}
}

type Form struct{ Token string }

func NewForm() Form { return Form{Token: rand.Text()} }

func (f Form) Parse(w http.ResponseWriter, req *http.Request) bool {
	return f.ParseLimit(w, req, 1<<20)
}

func (f Form) ParseLimit(w http.ResponseWriter, req *http.Request, limit int64) bool {
	req.Body = http.MaxBytesReader(w, req.Body, limit)
	if err := req.ParseForm(); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "form is too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "invalid form", http.StatusBadRequest)
		}
		return false
	}
	if subtle.ConstantTimeCompare([]byte(req.PostForm.Get("csrf")), []byte(f.Token)) != 1 {
		http.Error(w, "reload the editor and try again", http.StatusForbidden)
		return false
	}
	return true
}
