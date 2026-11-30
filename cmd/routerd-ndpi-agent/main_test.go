// SPDX-License-Identifier: BSD-3-Clause

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/imksoo/routerd/pkg/dpi"
)

func TestAgentStopsAfterFirstPayloadPacketLimit(t *testing.T) {
	agent := newAgent(options{flowTTL: time.Hour, flowLimit: 100, firstPayloadPackets: 1}, nil)
	req := dpi.ClassifyRequest{
		L4Payload:         []byte{0x01, 0x02, 0x03},
		TransportProtocol: "udp",
		SrcAddress:        "192.0.2.10",
		SrcPort:           50000,
		DstAddress:        "198.51.100.10",
		DstPort:           50001,
	}
	_ = agent.Observe(context.Background(), req, time.Unix(100, 0))
	second := agent.Observe(context.Background(), req, time.Unix(101, 0))
	stats := agent.Status().Stats
	if second.Reason != "flow_packet_limit_reached" {
		t.Fatalf("second = %+v", second)
	}
	if stats.BackendPackets != 1 || stats.SkippedPackets != 1 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestRunDaemonRejectsNonSocketPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-socket")
	if err := os.WriteFile(path, []byte("do not remove"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := runDaemon([]string{"--socket", path}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "refusing to remove non-socket") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("path should remain: %v", err)
	}
}
