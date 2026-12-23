package main

import (
	"fmt"
	"strconv"
	"strings"
)

// containerLimits are the files a container finds its memory limit in: cgroup v2's, then v1's.
var containerLimits = []string{"/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory/memory.limit_in_bytes"}

// noLimit is a number no machine holds: cgroup v1 says it has no limit with one near the largest there is.
const noLimit = 1 << 60

// memoryLimit is what Go is told to stay under, nine tenths of the container's limit, with that limit: both 0
// when there is no container, when it has no limit, or when GOMEMLIMIT says one, which Go has read by itself. The
// tenth is for what the kernel counts and Go does not, such as the pages of files, so that Go collects harder
// before the kernel kills the process and not at the moment it does.
func memoryLimit(read func(string) ([]byte, error), env func(string) (string, bool)) (limit, container int64) {
	if chosen, _ := env("GOMEMLIMIT"); chosen != "" {
		return 0, 0
	}
	for _, path := range containerLimits {
		content, err := read(path)
		if err != nil {
			continue
		}
		container, err := strconv.ParseInt(strings.TrimSpace(string(content)), 10, 64)
		if err != nil || container <= 0 || container >= noLimit {
			return 0, 0
		}
		return container - container/10, container
	}
	return 0, 0
}

// memoryLine is what the start log says of it.
func memoryLine(limit, container int64) string {
	return fmt.Sprintf("memory: Go collects harder from %d MiB, nine tenths of the container's limit of %d MiB", limit>>20, container>>20)
}
