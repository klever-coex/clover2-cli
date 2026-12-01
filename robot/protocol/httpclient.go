package protocol

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	robotv1 "github.com/klever-coex/clover2-cli/robot/protocol/gen/clover2/robot/v1"
)

// Caller delivers a Request and returns the Response of the same kind.
// Any failure, transport or agent side, is reported as *Error.
type Caller interface {
	Call(ctx context.Context, req *robotv1.Request) (*robotv1.Response, error)
}

type httpCaller struct {
	base  string
	token string
	http  *http.Client
}

func NewHTTP(url, token string) Caller {
	return &httpCaller{
		base:  strings.TrimSuffix(url, "/"),
		token: token,
		http:  &http.Client{},
	}
}

func (c *httpCaller) Call(ctx context.Context, req *robotv1.Request) (*robotv1.Response, error) {
	body, err := Marshal(ContentTypeJSON, req)
	if err != nil {
		return nil, NewError(robotv1.ErrorCode_ERROR_CODE_INTERNAL, "encode request: %v", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+Route, bytes.NewReader(body))
	if err != nil {
		return nil, NewError(robotv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "bad agent address %s: %v", c.base, err)
	}

	httpReq.Header.Set("Content-Type", ContentTypeJSON)
	httpReq.Header.Set("Accept", ContentTypeJSON)
	if c.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, &Error{
			Code:    robotv1.ErrorCode_ERROR_CODE_UNAVAILABLE,
			Message: fmt.Sprintf("agent unreachable at %s", c.base),
			Err:     err,
		}
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxMessageBytes))
	if err != nil {
		return nil, NewError(robotv1.ErrorCode_ERROR_CODE_UNAVAILABLE, "reading agent response: %v", err)
	}

	var out robotv1.Response
	if err := Unmarshal(resp.Header.Get("Content-Type"), data, &out); err != nil {
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return nil, NewError(robotv1.ErrorCode_ERROR_CODE_UNSPECIFIED, "agent error (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(data)))
		}

		return nil, NewError(robotv1.ErrorCode_ERROR_CODE_INTERNAL, "invalid agent response: %v", err)
	}

	if out.Error != nil {
		return nil, NewError(out.Error.GetCode(), "%s", out.Error.GetMessage())
	}

	return &out, nil
}

var _ Caller = (*httpCaller)(nil)
