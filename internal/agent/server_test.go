package agent

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/klever-coex/clover2-cli/robot/protocol"
	robotv1 "github.com/klever-coex/clover2-cli/robot/protocol/gen/clover2/robot/v1"

	"github.com/klever-coex/clover2-cli/internal/robot"
)

const testToken = "secret"

func newTestServer(t *testing.T, caller protocol.Caller) *httptest.Server {
	t.Helper()

	if caller == nil {
		caller = robot.NewDispatch(robot.Options{AgentVersion: "test-version"})
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(New(Options{Token: []byte(testToken), Log: log}, caller).Handler())
	t.Cleanup(srv.Close)

	return srv
}

func TestHTTPRoundTrip(t *testing.T) {
	srv := newTestServer(t, nil)
	ctx := context.Background()

	tests := []struct {
		name string
		req  *robotv1.Request
		want func(resp *robotv1.Response) bool
	}{
		{
			"health",
			&robotv1.Request{RequestId: "r1", Command: &robotv1.Request_Health{Health: &robotv1.HealthRequest{}}},
			func(r *robotv1.Response) bool {
				h := r.GetHealth()

				return r.GetRequestId() == "r1" && h.GetAgentVersion() == "test-version" && h.GetRobotName() != ""
			},
		},
		{
			"info",
			&robotv1.Request{RequestId: "r2", Command: &robotv1.Request_Info{Info: &robotv1.InfoRequest{}}},
			func(r *robotv1.Response) bool {
				i := r.GetInfo()

				return i.GetAgentVersion() == "test-version" && i.GetHostname() != "" && i.GetArch() != "" && i.GetCapabilities() != nil
			},
		},
		{
			"hostname",
			&robotv1.Request{RequestId: "r3", Command: &robotv1.Request_HostnameGet{HostnameGet: &robotv1.HostnameGetRequest{}}},
			func(r *robotv1.Response) bool { return r.GetHostnameGet().GetHostname() != "" },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := protocol.NewHTTP(srv.URL, testToken).Call(ctx, tt.req)
			if err != nil {
				t.Fatal(err)
			}

			if resp.GetError() != nil || !tt.want(resp) {
				t.Fatalf("response = %v", resp)
			}
		})
	}
}

func TestBinaryMatchesJSON(t *testing.T) {
	srv := newTestServer(t, nil)
	req := &robotv1.Request{RequestId: "r1", Command: &robotv1.Request_Info{Info: &robotv1.InfoRequest{}}}

	send := func(contentType string) *robotv1.Response {
		body, err := protocol.Marshal(contentType, req)
		if err != nil {
			t.Fatal(err)
		}

		httpReq, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL+protocol.Route, bytes.NewReader(body))
		httpReq.Header.Set("Content-Type", contentType)
		httpReq.Header.Set("Authorization", "Bearer "+testToken)

		resp, err := http.DefaultClient.Do(httpReq)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()

		data := readAll(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d: %s", resp.StatusCode, data)
		}

		var out robotv1.Response
		if err := protocol.Unmarshal(resp.Header.Get("Content-Type"), data, &out); err != nil {
			t.Fatal(err)
		}

		return &out
	}

	if !proto.Equal(send(protocol.ContentTypeJSON), send(protocol.ContentTypeProto)) {
		t.Fatal("json and protobuf responses differ")
	}
}

func TestHTTPStatuses(t *testing.T) {
	srv := newTestServer(t, nil)
	panicSrv := newTestServer(t, panicCaller{})

	tests := []struct {
		name        string
		token       string
		contentType string
		body        string
		status      int
		code        robotv1.ErrorCode
		panic       bool
	}{
		{"no token", "", protocol.ContentTypeJSON, `{}`, http.StatusUnauthorized, robotv1.ErrorCode_ERROR_CODE_PERMISSION_DENIED, false},
		{"bad token", "wrong", protocol.ContentTypeJSON, `{}`, http.StatusUnauthorized, robotv1.ErrorCode_ERROR_CODE_PERMISSION_DENIED, false},
		{"broken json", testToken, protocol.ContentTypeJSON, `{`, http.StatusBadRequest, robotv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, false},
		{"broken protobuf", testToken, protocol.ContentTypeProto, "\xff\xff\xff", http.StatusBadRequest, robotv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, false},
		{"empty command", testToken, protocol.ContentTypeJSON, `{"requestId":"r9"}`, http.StatusBadRequest, robotv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, false},
		{"panic", testToken, protocol.ContentTypeJSON, `{"requestId":"r9","info":{}}`, http.StatusInternalServerError, robotv1.ErrorCode_ERROR_CODE_INTERNAL, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			url := srv.URL + protocol.Route
			if tt.panic {
				url = panicSrv.URL + protocol.Route
			}

			req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", tt.contentType)
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			data := readAll(t, resp)
			if resp.StatusCode != tt.status {
				t.Fatalf("status = %d, want %d: %s", resp.StatusCode, tt.status, data)
			}

			var out robotv1.Response
			if err := protocol.Unmarshal(resp.Header.Get("Content-Type"), data, &out); err != nil {
				t.Fatal(err)
			}

			if out.GetError().GetCode() != tt.code {
				t.Fatalf("code = %v, want %v", out.GetError().GetCode(), tt.code)
			}
		})
	}
}

type panicCaller struct{}

func (panicCaller) Call(context.Context, *robotv1.Request) (*robotv1.Response, error) {
	panic("boom")
}

func TestEnsureTokenTrims(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "agent.token")

	token, err := EnsureToken(path)
	if err != nil {
		t.Fatal(err)
	}

	if len(token) != 64 {
		t.Fatalf("generated token = %q", token)
	}

	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, err = %v", info.Mode().Perm(), err)
	}

	if err := os.WriteFile(path, []byte("abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if token, err = EnsureToken(path); err != nil || string(token) != "abc" {
		t.Fatalf("token = %q, err = %v", token, err)
	}

	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := EnsureToken(path); err == nil {
		t.Fatal("empty token file accepted")
	}
}

func readAll(t *testing.T, resp *http.Response) []byte {
	t.Helper()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	return data
}
