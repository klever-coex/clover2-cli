package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/klever-coex/clover2-cli/internal/robot"

	"github.com/klever-coex/clover2-cli/robot/protocol"
	robotv1 "github.com/klever-coex/clover2-cli/robot/protocol/gen/clover2/robot/v1"

	"github.com/docker/docker/client"
)

const (
	DefaultPort      = "7550"
	DefaultListen    = "127.0.0.1:" + DefaultPort
	DefaultTokenFile = "/etc/clover2/agent.token"
	shutdownGrace    = 5 * time.Second

	dockerPingTimeout = 2 * time.Second
)

type Options struct {
	Token []byte
	Log   *slog.Logger
}

type server struct {
	opts   Options
	caller protocol.Caller
}

func New(opts Options, caller protocol.Caller) *server {
	if opts.Log == nil {
		opts.Log = slog.Default()
	}

	return &server{opts: opts, caller: caller}
}

func (s *server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST "+protocol.Route, s.rpc)

	var h http.Handler = m
	if len(s.opts.Token) > 0 {
		h = s.withAuth(h)
	}

	h = s.withRecovery(h)

	return s.withLogging(h)
}

func (s *server) rpc(w http.ResponseWriter, r *http.Request) {
	var req robotv1.Request

	data, err := io.ReadAll(io.LimitReader(r.Body, protocol.MaxMessageBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "", protocol.NewError(robotv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "reading request: %v", err))
		return
	}

	if err := protocol.Unmarshal(r.Header.Get("Content-Type"), data, &req); err != nil {
		writeError(w, http.StatusBadRequest, "", protocol.NewError(robotv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "invalid request: %v", err))
		return
	}

	resp, err := s.caller.Call(r.Context(), &req)
	if err != nil {
		writeError(w, statusOf(err), req.GetRequestId(), err)
		return
	}

	writeResponse(w, http.StatusOK, resp)
}

func Serve(ctx context.Context, listen, tokenFile, version string) error {
	var token []byte
	if tokenFile == "" {
		fmt.Fprintln(os.Stderr, "warning: running WITHOUT auth: anyone on the network can execute commands via this agent; pass --token-file to enable")
	} else {
		t, err := EnsureToken(tokenFile)
		if err != nil {
			return err
		}

		token = t
		slog.Info("agent token ready", "file", tokenFile)
	}

	if _, _, err := net.SplitHostPort(listen); err != nil {
		return fmt.Errorf("bad listen address '%s': %w", listen, err)
	}

	dockerCli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return fmt.Errorf("docker client init: %w", err)
	}

	caps := newCapabilitySet(dockerProbe(dockerCli))
	go caps.run(ctx)

	agentServer := New(Options{
		Token: token,
	}, robot.NewDispatch(robot.Options{
		AgentVersion: version,
		Capabilities: caps.snapshot,
	}))

	srv := &http.Server{
		Addr:              listen,
		Handler:           agentServer.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	slog.Info("agent listening", "addr", listen, "auth", len(token) > 0)

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Warn("graceful shutdown failed", "err", err)
		}
	}()

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}

	return nil
}

func EnsureToken(path string) ([]byte, error) {
	if token, err := os.ReadFile(path); err == nil {
		if len(token) == 0 {
			return nil, fmt.Errorf("token file %s is empty; remove it and restart to generate a new one", path)
		}

		return bytes.TrimSpace(token), nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("token file %s is not readable: %w", path, err)
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}

	token := []byte(hex.EncodeToString(raw))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	if err := os.WriteFile(path, token, 0o600); err != nil {
		return nil, err
	}

	return token, nil
}
