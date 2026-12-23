package main

import (
	"errors"
	"io/fs"
	"testing"
)

func TestTheMemoryLimitLeavesRoomForWhatGoDoesNotCount(t *testing.T) {
	const v2, v1 = "/sys/fs/cgroup/memory.max", "/sys/fs/cgroup/memory/memory.limit_in_bytes"
	const mebibytes1536 = 1610612736
	cases := []struct {
		name          string
		files         map[string]string
		env           map[string]string
		wantLimit     int64
		wantContainer int64
	}{
		{"nine tenths of the container's limit", map[string]string{v2: "1610612736\n"}, nil, 1449551463, mebibytes1536},
		{"a limit of cgroup v1", map[string]string{v1: "1610612736\n"}, nil, 1449551463, mebibytes1536},
		{"an empty GOMEMLIMIT is none, as Go reads it", map[string]string{v2: "1610612736\n"}, map[string]string{"GOMEMLIMIT": ""}, 1449551463, mebibytes1536},
		{"a GOMEMLIMIT the deployer set wins", map[string]string{v2: "1610612736\n"}, map[string]string{"GOMEMLIMIT": "1GiB"}, 0, 0},
		{"a GOMEMLIMIT turned off stays off", map[string]string{v2: "1610612736\n"}, map[string]string{"GOMEMLIMIT": "off"}, 0, 0},
		{"a container with no limit", map[string]string{v2: "max\n"}, nil, 0, 0},
		{"cgroup v1's way to say no limit", map[string]string{v1: "9223372036854771712\n"}, nil, 0, 0},
		{"no container", nil, nil, 0, 0},
		{"a file that holds no number", map[string]string{v2: "lots\n"}, nil, 0, 0},
		{"a limit of nothing", map[string]string{v2: "0\n"}, nil, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			read := func(path string) ([]byte, error) {
				content, held := tc.files[path]
				if !held {
					return nil, fs.ErrNotExist
				}
				return []byte(content), nil
			}
			env := func(name string) (string, bool) {
				value, set := tc.env[name]
				return value, set
			}

			limit, container := memoryLimit(read, env)

			if limit != tc.wantLimit || container != tc.wantContainer {
				t.Errorf("the limit is %d of a container's %d, want %d of %d", limit, container, tc.wantLimit, tc.wantContainer)
			}
		})
	}
}

func TestAMemoryLimitThatCannotBeReadIsNone(t *testing.T) {
	unreadable := func(string) ([]byte, error) { return nil, errors.New("permission denied") }

	if limit, container := memoryLimit(unreadable, noEnv); limit != 0 || container != 0 {
		t.Errorf("the limit is %d of a container's %d, want none", limit, container)
	}
}

func TestTheMemoryLineSaysBothNumbers(t *testing.T) {
	const want = "memory: Go collects harder from 1382 MiB, nine tenths of the container's limit of 1536 MiB"
	if got := memoryLine(1449551463, 1610612736); got != want {
		t.Errorf("the line is %q, want %q", got, want)
	}
}
