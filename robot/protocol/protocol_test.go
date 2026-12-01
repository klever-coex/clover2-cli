package protocol

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	robotv1 "github.com/klever-coex/clover2-cli/robot/protocol/gen/clover2/robot/v1"
)

func sampleRequest() *robotv1.Request {
	return &robotv1.Request{
		RequestId: "req-1",
		Command:   &robotv1.Request_HostnameGet{HostnameGet: &robotv1.HostnameGetRequest{}},
	}
}

func TestCodecRoundTrip(t *testing.T) {
	for _, contentType := range []string{ContentTypeJSON, ContentTypeProto, ""} {
		data, err := Marshal(contentType, sampleRequest())
		if err != nil {
			t.Fatalf("%q marshal: %v", contentType, err)
		}

		var got robotv1.Request
		if err := Unmarshal(contentType, data, &got); err != nil {
			t.Fatalf("%q unmarshal: %v", contentType, err)
		}

		if !proto.Equal(sampleRequest(), &got) {
			t.Fatalf("%q round trip mismatch: %v", contentType, &got)
		}
	}

	data, err := Marshal(ContentTypeJSON, sampleRequest())
	if err != nil {
		t.Fatal(err)
	}

	want := `{"requestId":"req-1","hostnameGet":{}}`
	if strings.ReplaceAll(string(data), " ", "") != want {
		t.Fatalf("json = %s, want %s", data, want)
	}
}

func TestHTTPCall(t *testing.T) {
	var gotAuth, gotContentType string
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		if r.URL.Path != Route {
			w.WriteHeader(http.StatusNotFound)

			return
		}

		w.Header().Set("Content-Type", ContentTypeProto)
		data, _ := Marshal(ContentTypeProto, &robotv1.Response{
			RequestId: "req-1",
			Result:    &robotv1.Response_HostnameGet{HostnameGet: &robotv1.HostnameGetResponse{Hostname: "robot-1234"}},
		})
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	resp, err := NewHTTP(srv.URL+"/", "secret").Call(context.Background(), sampleRequest())
	if err != nil {
		t.Fatal(err)
	}

	if resp.GetHostnameGet().GetHostname() != "robot-1234" || resp.GetRequestId() != "req-1" {
		t.Fatalf("response = %v", resp)
	}

	if gotAuth != "Bearer secret" {
		t.Fatalf("auth = %q", gotAuth)
	}

	if gotContentType != ContentTypeJSON {
		t.Fatalf("content type = %q", gotContentType)
	}

	if strings.ReplaceAll(string(gotBody), " ", "") != `{"requestId":"req-1","hostnameGet":{}}` {
		t.Fatalf("body = %s", gotBody)
	}
}

func TestHTTPErrors(t *testing.T) {
	newServer := func(status int, body string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", ContentTypeJSON)
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	}

	tests := []struct {
		name    string
		status  int
		body    string
		code    robotv1.ErrorCode
		message string
	}{
		{"agent error", http.StatusForbidden, `{"error":{"code":"ERROR_CODE_PERMISSION_DENIED","message":"nope"}}`, robotv1.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "nope"},
		{"agent error 200", http.StatusOK, `{"error":{"code":"ERROR_CODE_INTERNAL","message":"boom"}}`, robotv1.ErrorCode_ERROR_CODE_INTERNAL, "boom"},
		{"bad body", http.StatusBadGateway, "<html>502</html>", robotv1.ErrorCode_ERROR_CODE_UNSPECIFIED, "agent error (HTTP 502): <html>502</html>"},
		{"bad body 200", http.StatusOK, "{", robotv1.ErrorCode_ERROR_CODE_INTERNAL, "invalid agent response"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newServer(tt.status, tt.body)
			defer srv.Close()

			_, err := NewHTTP(srv.URL, "").Call(context.Background(), sampleRequest())

			var perr *Error
			if !errors.As(err, &perr) {
				t.Fatalf("err = %v, want *Error", err)
			}

			if perr.Code != tt.code {
				t.Fatalf("code = %v, want %v", perr.Code, tt.code)
			}

			if !strings.HasPrefix(perr.Error(), tt.message) {
				t.Fatalf("message = %q, want prefix %q", perr.Error(), tt.message)
			}
		})
	}
}

func TestHTTPUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()

	_, err := NewHTTP(url, "").Call(context.Background(), sampleRequest())

	var perr *Error
	if !errors.As(err, &perr) || perr.Code != robotv1.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Fatalf("err = %v, want UNAVAILABLE", err)
	}

	if !strings.HasPrefix(err.Error(), "agent unreachable at "+url+": ") {
		t.Fatalf("message = %q", err.Error())
	}
}
