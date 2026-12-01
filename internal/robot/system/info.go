package system

import (
	"runtime"

	robotv1 "github.com/klever-coex/clover2-cli/robot/protocol/gen/clover2/robot/v1"
)

func Info(agentVersion string) *robotv1.Info {
	total, free := diskUsage("/")
	memTotal, memAvail := memInfo()

	return &robotv1.Info{
		AgentVersion: agentVersion,
		Os:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		Distro:       distro(),
		Hostname:     Hostname(),
		AgentUser:    agentUser(),
		Disk:         &robotv1.DiskInfo{TotalBytes: total, FreeBytes: free},
		Mem:          &robotv1.MemInfo{TotalBytes: memTotal, AvailableBytes: memAvail},
	}
}
