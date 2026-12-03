# clover2-cli

Clover2 platform manager: release pipeline (project versions, artifacts) and robot fleet management. One static Go binary.

## Install

Download a binary from [releases](https://github.com/klever-coex/clover2-cli/releases)
(`clover2-cli-linux-amd64`, `clover2-cli-linux-arm64`), put it
on PATH and make it executable:

```bash
curl -fsSL https://github.com/klever-coex/clover2-cli/releases/latest/download/install.sh | sh
```

Or install the deb package - it also installs shell completions and the
agent systemd unit (`clover2-agent.service`, running on `0.0.0.0:7550`):

```bash
sudo dpkg -i clover2-cli_0.1.0_linux_arm64.deb
sudo systemctl status clover2-agent
```

## Usage

```bash
clover2 version status
clover2 version bump rc
clover2 artifact push build/app.tar.gz
```

## Robot management

The same commands run on the current machine or on a remote robot. Remotely,
the name is the robot's hostname and the command goes to its agent over HTTP:

```bash
clover2 info                      # this machine
clover2 hostname get --json
clover2 robot robot-1234 info     # http://robot-1234:7550
clover2 robot robot-1234 health
```

`--agent URL` overrides the address, `--token-file PATH` the bearer token
(default: `<user config dir>/clover2/robots/<name>.token`). On the robot,
start the agent with `clover2 agent run` or install it as a service with
`sudo clover2 agent install`; pass `--token-file` to require a token.

Exit codes: `5` agent unreachable, `4` rejected request, `6` not found.

## Using the protocol from Go

`robot/` is a separate module holding the contract and the client transports.
Any Go program can talk to an agent without importing this CLI:

```go
import "github.com/klever-coex/clover2-cli/robot/protocol"

caller := protocol.NewHTTP("http://robot-1234:7550", token)
resp, err := caller.Call(ctx, &robotv1.Request{Command: &robotv1.Request_Info{Info: &robotv1.InfoRequest{}}})
```

After changing `robot/protocol/proto`, regenerate and commit the output:
`cd robot && buf generate`.
