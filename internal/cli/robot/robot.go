package robotcmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/klever-coex/clover2-cli/internal/agent"
	"github.com/klever-coex/clover2-cli/internal/cliapp"
	"github.com/klever-coex/clover2-cli/internal/robot"

	"github.com/klever-coex/clover2-cli/robot/protocol"
	robotv1 "github.com/klever-coex/clover2-cli/robot/protocol/gen/clover2/robot/v1"
)

// Opener returns the caller a command talks to.
type Opener func(cmd *cobra.Command, name string) (protocol.Caller, error)

// Local runs commands in the current process; name is ignored.
func Local(*cobra.Command, string) (protocol.Caller, error) {
	return robot.NewDispatch(robot.Options{AgentVersion: cliapp.Version}), nil
}

// Remote resolves a robot by name and returns an HTTP caller for it.
func Remote(cmd *cobra.Command, name string) (protocol.Caller, error) {
	url := "http://" + name + ":" + agent.DefaultPort
	if v, _ := cmd.Flags().GetString("agent"); v != "" {
		url = v
	}

	token, err := readToken(cmd, name)
	if err != nil {
		return nil, err
	}

	return protocol.NewHTTP(url, token), nil
}

func RemoteFlags(cmd *cobra.Command) {
	cmd.PersistentFlags().String("agent", "", "agent base URL (default: http://<name>:"+agent.DefaultPort+")")
	cmd.PersistentFlags().String("token-file", "", "bearer token file (default: <user config dir>/clover2/robots/<name>.token)")
}

// Commands builds health, info and hostname get; the same set is attached
// to the root (opener = Local) and to 'clover2 robot <name>' (opener = Remote).
func Commands(open Opener) []*cobra.Command {
	run := func(cmd *cobra.Command, name string, command func() *robotv1.Request, pick func(*robotv1.Response) proto.Message) error {
		caller, err := open(cmd, name)
		if err != nil {
			return err
		}

		resp, err := caller.Call(cmd.Context(), command())
		if err != nil {
			return callErr(err)
		}

		msg := pick(resp)
		if msg == nil {
			return callErr(protocol.NewError(robotv1.ErrorCode_ERROR_CODE_INTERNAL, "agent returned an unexpected response"))
		}

		return emit(cmd, msg)
	}

	health := &cobra.Command{
		Use:   "health",
		Short: "Agent version and uptime",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, "", func() *robotv1.Request {
				return &robotv1.Request{RequestId: requestID(), Command: &robotv1.Request_Health{Health: &robotv1.HealthRequest{}}}
			}, func(r *robotv1.Response) proto.Message {
				return r.GetHealth()
			})
		},
	}

	info := &cobra.Command{
		Use:   "info",
		Short: "Robot system information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, "", func() *robotv1.Request {
				return &robotv1.Request{RequestId: requestID(), Command: &robotv1.Request_Info{Info: &robotv1.InfoRequest{}}}
			}, func(r *robotv1.Response) proto.Message {
				return r.GetInfo()
			})
		},
	}

	hostname := &cobra.Command{
		Use:   "hostname",
		Short: "Robot hostname",
		Args:  cobra.NoArgs,
	}

	hostname.AddCommand(&cobra.Command{
		Use:   "get",
		Short: "Print the hostname",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd, "", func() *robotv1.Request {
				return &robotv1.Request{RequestId: requestID(), Command: &robotv1.Request_HostnameGet{HostnameGet: &robotv1.HostnameGetRequest{}}}
			}, func(r *robotv1.Response) proto.Message {
				return r.GetHostnameGet()
			})
		},
	})

	for _, c := range []*cobra.Command{health, info, hostname.Commands()[0]} {
		cliapp.PayloadFlags(c)
	}

	return []*cobra.Command{health, info, hostname}
}

func requestID() string {
	return fmt.Sprint(time.Now().UnixNano())
}

func callErr(err error) error {
	code := cliapp.ExitGeneric

	var perr *protocol.Error
	if errors.As(err, &perr) {
		switch perr.Code {
		case robotv1.ErrorCode_ERROR_CODE_NOT_FOUND:
			code = cliapp.ExitNotFound
		case robotv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT:
			code = cliapp.ExitBadArgument
		case robotv1.ErrorCode_ERROR_CODE_UNAVAILABLE:
			code = cliapp.ExitNetwork
		}
	}

	return &cliapp.Error{Code: code, Err: err}
}

func emit(cmd *cobra.Command, msg proto.Message) error {
	data, err := protojson.Marshal(msg)
	if err != nil {
		return err
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	var res result
	if err := dec.Decode(&res); err != nil {
		return err
	}

	return cliapp.Emit(cmd, res)
}

type result map[string]any

func (r result) Data() any { return r }

func (r result) Text() string {
	keys := make([]string, 0, len(r))
	for k := range r {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, fmt.Sprintf("%s: %v", k, text(r[k])))
	}

	return strings.Join(lines, "\n")
}

func text(v any) any {
	switch v.(type) {
	case map[string]any, []any:
		raw, _ := json.Marshal(v)
		return string(raw)
	}

	return v
}

func readToken(cmd *cobra.Command, name string) (string, error) {
	path, _ := cmd.Flags().GetString("token-file")
	if path == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", cliapp.ExitErrorf(cliapp.ExitBadArgument, "token file: %v", err)
		}

		path = filepath.Join(dir, "clover2", "robots", name+".token")
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil
	}

	if err != nil {
		return "", cliapp.ExitErrorf(cliapp.ExitBadArgument, "token file: %v", err)
	}

	return strings.TrimSpace(string(data)), nil
}
