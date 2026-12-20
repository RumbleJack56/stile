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
	"strconv"
	"syscall"
	"time"

	"stile/web"
)

const (
	healthBody      = "stile\n"
	shutdownTimeout = 5 * time.Second
	defaultPort     = 4747
	portEnv         = "STILE_PORT"
)

// listen binds the daemon's port: $STILE_PORT when it is set (an error if that port is taken),
// else 4747, else any free port, so the page keeps one address and its saved settings.
func listen() (net.Listener, error) {
	if value := os.Getenv(portEnv); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("%s=%q is not a port number (1-65535)", portEnv, value)
		}
		listener, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, port))
		if err != nil {
			return nil, fmt.Errorf("%s=%d: %w: pick another port or unset it", portEnv, port, err)
		}
		return listener, nil
	}
	if listener, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, defaultPort)); err == nil {
		return listener, nil
	}
	log.Printf("port %d is taken, using a random port instead (set %s to choose one)", defaultPort, portEnv)
	return net.Listen("tcp", host+":0")
}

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

	listener, err := listen()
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
	mux.HandleFunc("PUT /api/projects/{id}/sessions/{session}/accepted", projects.announcing(projects.handleAccepted))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/apply", projects.announcing(projects.handleApply))
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}/hunks", projects.handleHunks)
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/annotations", projects.announcing(projects.handleAnnotate))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/comments", projects.announcing(projects.handleAddComment))
	mux.HandleFunc("PATCH /api/projects/{id}/sessions/{session}/comments/{comment}", projects.announcing(projects.handleEditComment))
	mux.HandleFunc("DELETE /api/projects/{id}/sessions/{session}/comments/{comment}", projects.announcing(projects.handleDeleteComment))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/comments/{comment}/reply", projects.announcing(projects.handleReply))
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
