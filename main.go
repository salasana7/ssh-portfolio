package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/log"
	"github.com/charmbracelet/ssh"
	"github.com/charmbracelet/wish"
	"github.com/charmbracelet/wish/bubbletea"
)

const (
	defaultPort    = "23234"
	maxSessions    = 20
	sessionTimeout = 5 * time.Minute
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	sessions := &sessionTracker{
		active: make(map[string]time.Time),
	}

	addr := net.JoinHostPort("0.0.0.0", port)

	s, err := wish.NewServer(
		wish.WithAddress(addr),
		wish.WithHostKeyPath("data/id_ed25519"),
		wish.WithMiddleware(
			bubbletea.Middleware(teaHandler),
			sessionLimiter(sessions),
			loggingMiddleware(),
		),
	)
	if err != nil {
		log.Fatal("Could not start server", "error", err)
	}

	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	log.Info("Starting SSH server", "addr", addr)
	go func() {
		if err := s.ListenAndServe(); err != nil {
			log.Fatal("Server error", "error", err)
		}
	}()

	<-done
	log.Info("Shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		log.Fatal("Shutdown error", "error", err)
	}
}

type sessionTracker struct {
	mu     sync.Mutex
	active map[string]time.Time
}

func (s *sessionTracker) add(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.active) >= maxSessions {
		return false
	}
	s.active[id] = time.Now()
	return true
}

func (s *sessionTracker) remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.active, id)
}

func sessionLimiter(tracker *sessionTracker) wish.Middleware {
	return func(next ssh.Handler) ssh.Handler {
		return func(sess ssh.Session) {
			id := fmt.Sprintf("%s-%d", sess.RemoteAddr().String(), time.Now().UnixNano())
			if !tracker.add(id) {
				fmt.Fprintln(sess, "Too many connections. Please try again later.")
				return
			}
			defer tracker.remove(id)

			ctx, cancel := context.WithTimeout(sess.Context(), sessionTimeout)
			defer cancel()
			go func() {
				<-ctx.Done()
				if ctx.Err() == context.DeadlineExceeded {
					sess.Close()
				}
			}()

			next(sess)
		}
	}
}

func loggingMiddleware() wish.Middleware {
	return func(next ssh.Handler) ssh.Handler {
		return func(sess ssh.Session) {
			log.Info("Connection",
				"remote", sess.RemoteAddr().String(),
				"user", sess.User(),
			)
			next(sess)
			log.Info("Disconnected", "remote", sess.RemoteAddr().String())
		}
	}
}
