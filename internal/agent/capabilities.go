package agent

import (
	"context"
	"sync/atomic"
	"time"

	robotv1 "github.com/klever-coex/clover2-cli/robot/protocol/gen/clover2/robot/v1"

	"github.com/docker/docker/client"
)

const capabilitiesRefreshInterval = 15 * time.Second

type probe func(ctx context.Context) bool

type capability struct {
	probe  probe
	cached atomic.Bool
}

func (c *capability) refresh(ctx context.Context) {
	c.cached.Store(c.probe(ctx))
}

type capabilitySet struct {
	docker capability
}

func newCapabilitySet(dockerProbe probe) *capabilitySet {
	return &capabilitySet{
		docker: capability{probe: dockerProbe},
	}
}

func dockerProbe(cli *client.Client) probe {
	return func(ctx context.Context) bool {
		pingCtx, cancel := context.WithTimeout(ctx, dockerPingTimeout)
		defer cancel()

		_, err := cli.Ping(pingCtx)

		return err == nil
	}
}

func (cs *capabilitySet) refresh(ctx context.Context) {
	cs.docker.refresh(ctx)
}

func (cs *capabilitySet) run(ctx context.Context) {
	cs.refresh(ctx)

	ticker := time.NewTicker(capabilitiesRefreshInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cs.refresh(ctx)
		}
	}
}

func (cs *capabilitySet) snapshot() *robotv1.Capabilities {
	return &robotv1.Capabilities{
		Docker: cs.docker.cached.Load(),
	}
}
