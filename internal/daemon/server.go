package daemon

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"stile/web"
)

const (
	healthBody      = "stile\n"
	shutdownTimeout = 5 * time.Second
)

func Serve() error {
	s, err := newState()
	if err != nil {
		return err
	}
	if s.running() {
		return fmt.Errorf("already running on %s (pid %d)", s.info.Addr(), s.info.PID)
	}

	dir, err := projectsDir()
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", host+":0")
	if err != nil {
		return err
	}
	defer listener.Close()

	s.info = Info{PID: os.Getpid(), Port: listener.Addr().(*net.TCPAddr).Port}
	if err := s.write(); err != nil {
		return err
	}
	defer s.remove()

	version := Version()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(versionHeader, version)
		fmt.Fprint(w, healthBody)
	})
	projects := &projectStore{dir: dir, events: newEventHub()}
	mux.HandleFunc("GET /api/events", projects.handleEvents)
	mux.HandleFunc("GET /api/projects", projects.handleListProjects)
	mux.HandleFunc("POST /api/projects", projects.handleRegister)
	mux.HandleFunc("GET /api/projects/{id}", projects.handleProject)
	mux.HandleFunc("POST /api/projects/{id}/sessions", projects.handleCreateSession)
	mux.HandleFunc("GET /api/projects/{id}/sessions", projects.handleListSessions)
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}", projects.handleSession)
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/base", projects.announcing(projects.handleSetBase))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/activity", projects.handleActivity)
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/brief", projects.announcing(projects.handleBrief))
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}/overview", projects.handleOverview)
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}/hunks", projects.handleHunks)
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/annotations", projects.announcing(projects.handleAnnotate))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/comments", projects.announcing(projects.handleAddComment))
	mux.HandleFunc("PATCH /api/projects/{id}/sessions/{session}/comments/{comment}", projects.announcing(projects.handleEditComment))
	mux.HandleFunc("DELETE /api/projects/{id}/sessions/{session}/comments/{comment}", projects.announcing(projects.handleDeleteComment))
	mux.HandleFunc("PUT /api/projects/{id}/sessions/{session}/review/overall", projects.announcing(projects.handleOverall))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/reviews", projects.announcing(projects.handleSubmitReview))
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}/reviews", projects.handleReviews)
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/reviews/{number}/done", projects.announcing(projects.handleCloseReview))

	uiFiles, err := web.Dist()
	if err != nil {
		return err
	}
	mux.Handle("GET /", uiHandler(uiFiles))
	server := &http.Server{Handler: mux}
	server.RegisterOnShutdown(projects.events.closeAll)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		server.Shutdown(shutdownCtx)
	}()

	log.Printf("listening on %s (pid %d)", s.info.Addr(), s.info.PID)
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
