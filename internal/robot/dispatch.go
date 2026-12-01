package robot

import (
	"context"
	"time"

	"github.com/klever-coex/clover2-cli/internal/robot/system"

	"github.com/klever-coex/clover2-cli/robot/protocol"
	robotv1 "github.com/klever-coex/clover2-cli/robot/protocol/gen/clover2/robot/v1"
)

type Options struct {
	AgentVersion string
	Started      time.Time
	Capabilities func() *robotv1.Capabilities
}

type dispatcher struct {
	opts Options
}

// NewDispatch returns a Caller that runs commands in the current process.
func NewDispatch(opts Options) protocol.Caller {
	if opts.Started.IsZero() {
		opts.Started = time.Now()
	}

	if opts.Capabilities == nil {
		opts.Capabilities = func() *robotv1.Capabilities { return &robotv1.Capabilities{} }
	}

	return &dispatcher{opts: opts}
}

func (d *dispatcher) Call(ctx context.Context, req *robotv1.Request) (*robotv1.Response, error) {
	if req.GetCommand() == nil {
		return nil, protocol.NewError(robotv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "missing command")
	}

	resp := &robotv1.Response{RequestId: req.GetRequestId()}

	switch req.GetCommand().(type) {
	case *robotv1.Request_Health:
		resp.Result = &robotv1.Response_Health{Health: &robotv1.Health{
			AgentVersion: d.opts.AgentVersion,
			RobotName:    system.Hostname(),
			UptimeS:      uint64(time.Since(d.opts.Started).Seconds()),
		}}
	case *robotv1.Request_Info:
		info := system.Info(d.opts.AgentVersion)
		info.Capabilities = d.opts.Capabilities()
		resp.Result = &robotv1.Response_Info{Info: info}
	case *robotv1.Request_HostnameGet:
		resp.Result = &robotv1.Response_HostnameGet{HostnameGet: &robotv1.HostnameGetResponse{Hostname: system.Hostname()}}
	}

	return resp, nil
}

var _ protocol.Caller = (*dispatcher)(nil)
