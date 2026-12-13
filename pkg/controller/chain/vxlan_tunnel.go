// SPDX-License-Identifier: BSD-3-Clause

package chain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/imksoo/routerd/pkg/api"
	"github.com/imksoo/routerd/pkg/apply"
	"github.com/imksoo/routerd/pkg/platform"
	"github.com/imksoo/routerd/pkg/vxlan"
)

type VXLANTunnelController struct {
	Router         *api.Router
	DeclaredRouter *api.Router
	Store          Store
}

type floodFDBEntry struct {
	Destination string
	Self        bool
	Permanent   bool
}

func (entry floodFDBEntry) exact() bool {
	return entry.Destination != "" && entry.Self && entry.Permanent
}

func (c VXLANTunnelController) Reconcile(ctx context.Context) error {
	if c.Store == nil || c.Router == nil || platform.CurrentOS() != platform.OSLinux {
		return nil
	}
	retained, err := apply.ConfiguredVXLANInterfaces(c.DeclaredRouter, c.Router)
	if err != nil {
		return err
	}
	out, err := c.command(ctx, "ip", "-j", "link", "show", "type", "vxlan")
	if err != nil {
		return fmt.Errorf("list VXLAN links: %w: %s", err, strings.TrimSpace(string(out)))
	}
	var links []struct {
		Name string `json:"ifname"`
	}
	if err := json.Unmarshal(out, &links); err != nil {
		return fmt.Errorf("decode VXLAN links: %w", err)
	}
	for _, link := range links {
		if link.Name != "" && !retained[link.Name] {
			if out, err := c.command(ctx, "ip", "link", "delete", "dev", link.Name, "type", "vxlan"); err != nil {
				return fmt.Errorf("delete VXLAN %s: %w: %s", link.Name, err, strings.TrimSpace(string(out)))
			}
		}
	}
	aliases := bridgeInterfaceAliases(c.Router)
	for _, resource := range c.Router.Spec.Resources {
		if resource.Kind != "VXLANTunnel" {
			continue
		}
		if err := c.reconcileResource(ctx, resource, aliases); err != nil {
			return err
		}
	}
	return nil
}

func (c VXLANTunnelController) reconcileResource(ctx context.Context, resource api.Resource, aliases map[string]string) error {
	spec, err := resource.VXLANTunnelSpec()
	if err != nil {
		return err
	}
	cfg := vxlan.Config{
		Name:              resource.Metadata.Name,
		IfName:            firstNonEmpty(spec.IfName, resource.Metadata.Name),
		VNI:               spec.VNI,
		LocalAddress:      spec.LocalAddress,
		Peers:             append([]string(nil), spec.Peers...),
		UnderlayInterface: aliases[spec.UnderlayInterface],
		UDPPort:           spec.UDPPort,
		MTU:               spec.MTU,
		Bridge:            aliases[spec.Bridge],
		OuterDF:           spec.OuterDF,
	}
	if cfg.UnderlayInterface == "" {
		cfg.UnderlayInterface = spec.UnderlayInterface
	}
	if spec.Bridge != "" && cfg.Bridge == "" {
		cfg.Bridge = spec.Bridge
	}
	status := c.baseStatus(cfg)
	observed, showErr := c.command(ctx, "ip", "-details", "link", "show", "dev", cfg.IfName)
	if showErr != nil && !linkObservationMissing(observed, showErr) {
		status["phase"], status["reason"], status["forwarding"], status["error"] = "Error", "LinkObserveFailed", "unknown", showErr.Error()
		return c.Store.SaveObjectStatus(api.NetAPIVersion, "VXLANTunnel", resource.Metadata.Name, status)
	}
	status["restartPersistent"] = false
	if showErr == nil && !vxlanDetailsConfigMatch(string(observed), cfg) {
		if err := requireVirtualLink(cfg.IfName); err != nil {
			return err
		}
		if _, err := c.command(ctx, "ip", "link", "set", "dev", cfg.IfName, "down"); err != nil {
			return err
		}
		if _, err := c.command(ctx, "ip", "link", "delete", "dev", cfg.IfName); err != nil {
			return err
		}
		showErr = errors.New("link removed for reconfiguration")
		status["recreated"] = true
	}
	if showErr != nil {
		if err := c.createVXLANDown(ctx, cfg); err != nil {
			return fmt.Errorf("VXLANTunnel/%s create failed: %w", resource.Metadata.Name, err)
		}
		status["created"] = true
	} else {
		if cfg.MTU != 0 {
			if _, err := c.command(ctx, "ip", "link", "set", "dev", cfg.IfName, "mtu", fmt.Sprint(cfg.MTU)); err != nil {
				return err
			}
		}
		if cfg.Bridge != "" {
			if _, err := c.command(ctx, "ip", "link", "set", "dev", cfg.IfName, "master", cfg.Bridge); err != nil {
				return err
			}
		}
	}
	if err := c.reconcileFloodFDB(ctx, cfg); err != nil {
		return err
	}
	if _, err := c.command(ctx, "ip", "link", "set", "dev", cfg.IfName, "up"); err != nil {
		return err
	}
	observed, err = c.command(ctx, "ip", "-details", "link", "show", "dev", cfg.IfName)
	if err != nil || !vxlanDetailsMatch(string(observed), cfg) {
		status["phase"] = "Drifted"
		status["reason"] = "ReadbackMismatch"
		status["forwarding"] = false
		if err != nil {
			status["error"] = err.Error()
		}
		return c.Store.SaveObjectStatus(api.NetAPIVersion, "VXLANTunnel", resource.Metadata.Name, status)
	}
	status["phase"] = "Healthy"
	status["forwarding"] = true
	status["lastEnabledAt"] = time.Now().UTC().Format(time.RFC3339Nano)
	return c.Store.SaveObjectStatus(api.NetAPIVersion, "VXLANTunnel", resource.Metadata.Name, status)
}

func (c VXLANTunnelController) createVXLANDown(ctx context.Context, cfg vxlan.Config) error {
	for _, command := range vxlan.CreateCommands(cfg) {
		if _, err := c.command(ctx, command[0], command[1:]...); err != nil {
			return err
		}
	}
	return nil
}

func (c VXLANTunnelController) reconcileFloodFDB(ctx context.Context, cfg vxlan.Config) error {
	out, err := c.command(ctx, "bridge", "fdb", "show", "dev", cfg.IfName)
	if err != nil {
		return fmt.Errorf("read flood FDB on %s: %w", cfg.IfName, err)
	}
	desired := map[string]bool{}
	for _, peer := range cfg.Peers {
		desired[peer] = true
	}
	observedEntries := allZeroFDBEntries(string(out))
	observedByPeer := map[string][]floodFDBEntry{}
	for _, entry := range observedEntries {
		observedByPeer[entry.Destination] = append(observedByPeer[entry.Destination], entry)
	}
	peersToDelete := make([]string, 0)
	for peer, entries := range observedByPeer {
		if desired[peer] && len(entries) == 1 && entries[0].exact() {
			continue
		}
		for range entries {
			peersToDelete = append(peersToDelete, peer)
		}
	}
	sort.Strings(peersToDelete)
	for _, peer := range peersToDelete {
		if _, err := c.command(ctx, "bridge", "fdb", "del", "00:00:00:00:00:00", "dev", cfg.IfName, "dst", peer); err != nil {
			return fmt.Errorf("delete stale flood FDB %s from %s: %w", peer, cfg.IfName, err)
		}
	}
	for _, peer := range cfg.Peers {
		entries := observedByPeer[peer]
		if len(entries) == 1 && entries[0].exact() {
			continue
		}
		if _, err := c.command(ctx, "bridge", "fdb", "append", "00:00:00:00:00:00", "dev", cfg.IfName, "dst", peer); err != nil {
			return err
		}
	}
	return nil
}

func allZeroFDBEntries(output string) []floodFDBEntry {
	out := []floodFDBEntry{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[0] != "00:00:00:00:00:00" {
			continue
		}
		entry := floodFDBEntry{}
		for i := 1; i+1 < len(fields); i++ {
			if fields[i] == "dst" {
				entry.Destination = fields[i+1]
			}
		}
		for _, field := range fields[1:] {
			entry.Self = entry.Self || field == "self"
			entry.Permanent = entry.Permanent || field == "permanent"
		}
		if entry.Destination != "" {
			out = append(out, entry)
		}
	}
	return out
}

// Physical interfaces and loopback cannot be replaced by a VXLAN link.
func requireVirtualLink(ifname string) error {
	path, err := filepath.EvalSymlinks(filepath.Join("/sys/class/net", ifname))
	if err != nil {
		return fmt.Errorf("observe interface %s: %w", ifname, err)
	}
	if ifname == "lo" || !strings.HasPrefix(path, "/sys/devices/virtual/net/") {
		return fmt.Errorf("interface %s is physical or loopback; cannot replace it with VXLAN", ifname)
	}
	return nil
}

func linkObservationMissing(output []byte, err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(string(output) + " " + err.Error())
	for _, marker := range []string{"not found", "does not exist", "cannot find device", "no such device"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func (c VXLANTunnelController) baseStatus(cfg vxlan.Config) map[string]any {
	return map[string]any{
		"phase":          "Pending",
		"ifname":         cfg.IfName,
		"vni":            cfg.VNI,
		"localAddress":   cfg.LocalAddress,
		"underlayIfname": cfg.UnderlayInterface,
		"bridgeIfname":   cfg.Bridge,
		"peers":          append([]string(nil), cfg.Peers...),
		"outerDF":        defaultVXLANOuterDF(cfg.OuterDF),
		"observedAt":     time.Now().UTC().Format(time.RFC3339Nano),
	}
}

func (c VXLANTunnelController) command(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

func vxlanDetailsMatch(observed string, cfg vxlan.Config) bool {
	if !vxlanLinkFlag(observed, "UP") || !vxlanDetailsConfigMatch(observed, cfg) {
		return false
	}
	if cfg.MTU != 0 && !strings.Contains(observed, " mtu "+fmt.Sprint(cfg.MTU)+" ") {
		return false
	}
	if cfg.Bridge != "" {
		return strings.Contains(observed, "master "+cfg.Bridge)
	}
	return true
}

func vxlanLinkFlag(observed, wanted string) bool {
	start := strings.Index(observed, "<")
	end := strings.Index(observed, ">")
	if start < 0 || end <= start {
		return false
	}
	for _, flag := range strings.Split(observed[start+1:end], ",") {
		if strings.TrimSpace(flag) == wanted {
			return true
		}
	}
	return false
}

func vxlanDetailsConfigMatch(observed string, cfg vxlan.Config) bool {
	port := cfg.UDPPort
	if port == 0 {
		port = 4789
	}
	for _, want := range []string{
		"vxlan id " + fmt.Sprint(cfg.VNI),
		"local " + cfg.LocalAddress,
		"dev " + cfg.UnderlayInterface,
		"dstport " + fmt.Sprint(port),
		"nolearning",
	} {
		if !strings.Contains(observed, want) {
			return false
		}
	}
	if !strings.Contains(observed, " df "+defaultVXLANOuterDF(cfg.OuterDF)) {
		return false
	}
	return true
}

func defaultVXLANOuterDF(value string) string {
	if value == "" {
		return "inherit"
	}
	return value
}
