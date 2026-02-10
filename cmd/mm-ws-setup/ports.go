package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	baseHTTP    = 8065
	baseMetrics = 8067
	baseGossip  = 8074
	portStep    = 10
	maxOffset   = 5746 // (65535 - baseGossip) / portStep
)

type portAllocation struct {
	Offset  int
	HTTP    int
	Metrics int
	Gossip  int
}

func allocatePorts(stateDir string) (*portAllocation, error) {
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}

	lockPath := filepath.Join(stateDir, "port_alloc.lock")
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	defer lockFile.Close()

	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		return nil, fmt.Errorf("acquire lock: %w", err)
	}
	defer syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)

	offsetPath := filepath.Join(stateDir, "next_port_offset")
	offset := 1

	data, err := os.ReadFile(offsetPath)
	if err == nil {
		parsed, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err == nil && parsed >= 1 {
			offset = parsed
		}
	}

	if offset > maxOffset {
		offset = 1
	}

	if err := os.WriteFile(offsetPath, []byte(strconv.Itoa(offset+1)+"\n"), 0644); err != nil {
		return nil, fmt.Errorf("write offset file: %w", err)
	}

	return &portAllocation{
		Offset:  offset,
		HTTP:    baseHTTP + offset*portStep,
		Metrics: baseMetrics + offset*portStep,
		Gossip:  baseGossip + offset*portStep,
	}, nil
}
