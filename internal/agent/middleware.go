package agent

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/klever-coex/clover2-cli/robot/protocol"
	robotv1 "github.com/klever-coex/clover2-cli/robot/protocol/gen/clover2/robot/v1"
)

func (s *server) withAuth(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		const prefix = "Bearer "

		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, prefix) ||
			subtle.ConstantTimeCompare([]byte(strings.TrimPrefix(auth, prefix)), s.opts.Token) != 1 {
			writeError(w, http.StatusUnauthorized, "", protocol.NewError(robotv1.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "missing or invalid bearer token"))
			return
		}

		next.ServeHTTP(w, r)
	}
}

func (s *server) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w}
		start := time.Now()

		next.ServeHTTP(rec, r)

		s.opts.Log.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func (s *server) withRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.opts.Log.Error("handler panic", "path", r.URL.Path, "panic", rec)
				writeError(w, http.StatusInternalServerError, "", protocol.NewError(robotv1.ErrorCode_ERROR_CODE_INTERNAL, "internal agent error"))
			}
		}()

		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.status = http.StatusOK
		r.wroteHeader = true
	}

	return r.ResponseWriter.Write(b)
}

func statusOf(err error) int {
	var perr *protocol.Error
	if !errors.As(err, &perr) {
		return http.StatusInternalServerError
	}

	switch perr.Code {
	case robotv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT:
		return http.StatusBadRequest
	case robotv1.ErrorCode_ERROR_CODE_NOT_FOUND:
		return http.StatusNotFound
	case robotv1.ErrorCode_ERROR_CODE_PERMISSION_DENIED:
		return http.StatusUnauthorized
	case robotv1.ErrorCode_ERROR_CODE_UNAVAILABLE:
		return http.StatusServiceUnavailable
	}

	return http.StatusInternalServerError
}

func writeResponse(w http.ResponseWriter, status int, resp *robotv1.Response) {
	writeMessage(w, status, resp)
}

func writeError(w http.ResponseWriter, status int, requestID string, err error) {
	var perr *protocol.Error
	if !errors.As(err, &perr) {
		perr = protocol.NewError(robotv1.ErrorCode_ERROR_CODE_INTERNAL, "internal agent error")
	}

	writeMessage(w, status, &robotv1.Response{
		RequestId: requestID,
		Error:     &robotv1.Error{Code: perr.Code, Message: perr.Message},
	})
}

func writeMessage(w http.ResponseWriter, status int, msg proto.Message) {
	data, err := protocol.Marshal(protocol.ContentTypeJSON, msg)
	if err != nil {
		http.Error(w, "encode response", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", protocol.ContentTypeJSON)
	w.WriteHeader(status)
	_, _ = w.Write(data)
}
