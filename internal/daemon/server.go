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
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"stile/internal/gitdeps"
	"stile/web"
)

const (
	healthBody      = "stile\n"
	shutdownTimeout = 2*gitdeps.SlowLimit + time.Minute
	defaultPort     = 4747
	portEnv         = "STILE_PORT"
)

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
	lock, err := s.lock()
	if errors.Is(err, syscall.EWOULDBLOCK) {
		if s.running() {
			return fmt.Errorf("already running on %s (pid %d)", s.info.Addr(), s.info.PID)
		}
		return errors.New("another stile daemon is still finishing its work or just starting: try again in a moment")
	}
	if err != nil {
		return err
	}
	defer lock.Close()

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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	version := Version()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(versionHeader, version)
		fmt.Fprint(w, healthBody)
	})
	projects := &projectStore{serving: ctx, dir: dir, events: newEventHub(), hunks: openHunkCache(filepath.Join(s.dir, "hunks"), version)}
	mux.HandleFunc("GET /api/events", projects.handleEvents)
	mux.HandleFunc("GET /api/projects", projects.handleListProjects)
	mux.HandleFunc("POST /api/projects", projects.handleRegister)
	mux.HandleFunc("GET /api/projects/{id}", projects.handleProject)
	mux.HandleFunc("POST /api/projects/{id}/sessions", projects.handleCreateSession)
	mux.HandleFunc("GET /api/projects/{id}/sessions", projects.handleListSessions)
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}", projects.handleSession)
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/repair", projects.announcing(projects.onDamaged(projects.repair, "repair the session")))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/remove", projects.announcing(projects.onDamaged(projects.remove, "remove the session")))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/base", projects.announcing(projects.handleSetBase))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/activity", projects.handleActivity)
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/brief", projects.announcing(projects.handleBrief))
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}/overview", projects.handleOverview)
	mux.HandleFunc("PUT /api/projects/{id}/sessions/{session}/accepted", projects.announcing(projects.handleAccepted))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/apply", projects.announcing(projects.handleApply))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/archive", projects.announcing(projects.handleArchive))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/sync", projects.announcing(projects.handleSync))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/sync/done", projects.announcing(projects.handleSyncDone))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/sync/continue", projects.announcing(projects.handleSyncContinue))
	mux.HandleFunc("POST /api/projects/{id}/sessions/{session}/sync/cancel", projects.announcing(projects.handleSyncCancel))
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}/hunks", projects.handleHunks)
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}/handover", projects.handleHandover)
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}/siblings", projects.handleSiblings)
	mux.HandleFunc("GET /api/projects/{id}/sessions/{session}/standing", projects.handleStanding)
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
	server := &http.Server{Handler: refuseOtherSites(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, apiPrefix) {
			w.Header().Set("Cache-Control", "no-store")
		}
		mux.ServeHTTP(w, req)
	}))}

	stopped := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		stopped <- server.Shutdown(shutdownCtx)
	}()

	log.Printf("listening on %s (pid %d)", s.info.Addr(), s.info.PID)
	go projects.settleSyncs()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	if err := <-stopped; err != nil {
		return fmt.Errorf("stopped with requests still running: %w", err)
	}
	return nil
}
