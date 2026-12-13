// SPDX-License-Identifier: BSD-3-Clause

package chain

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/imksoo/routerd/pkg/api"
	"github.com/imksoo/routerd/pkg/bus"
	"github.com/imksoo/routerd/pkg/daemonapi"
	"github.com/imksoo/routerd/pkg/eventlog"
	"github.com/imksoo/routerd/pkg/logstore"
	"github.com/imksoo/routerd/pkg/platform"
)

type LogRetentionController struct {
	StatePath string
	Router    *api.Router
	Bus       *bus.Bus
	Store     Store
}

const logRetentionInterval = time.Hour

func (c LogRetentionController) Reconcile(ctx context.Context) error {
	if c.Router == nil || c.Store == nil {
		return nil
	}
	type policy struct {
		resource api.Resource
		spec     api.LogRetentionSpec
		targets  []api.LogRetentionTargetSpec
	}
	var policies []policy
	var errs []error
	archives := map[logRetentionSignal]int{}
	for _, resource := range c.Router.Spec.Resources {
		if resource.APIVersion != api.SystemAPIVersion || resource.Kind != "LogRetention" {
			continue
		}
		spec, err := resource.LogRetentionSpec()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		targets := logRetentionTargets(c.Router, spec, c.StatePath)
		policies = append(policies, policy{resource: resource, spec: spec, targets: targets})
		if len(spec.Sinks) > 0 {
			for _, target := range targets {
				for _, signal := range target.Signals {
					archives[logRetentionSignal{filepath.Clean(target.File), signal}]++
				}
			}
		}
	}
	for _, policy := range policies {
		if err := ctx.Err(); err != nil {
			return err
		}
		status := c.Store.ObjectStatus(api.SystemAPIVersion, "LogRetention", policy.resource.Metadata.Name)
		if !retentionDue(status, policy.spec.Schedule) {
			continue
		}
		err := c.reconcileRetention(ctx, policy.resource, policy.spec, policy.targets, archives)
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if status == nil {
			status = map[string]any{}
		}
		status["phase"] = "Error"
		status["reason"] = err.Error()
		status["lastAttemptAt"] = time.Now().UTC().Format(time.RFC3339Nano)
		errs = append(errs, err, c.Store.SaveObjectStatus(api.SystemAPIVersion, "LogRetention", policy.resource.Metadata.Name, status))
	}
	// The event journal enforces its age bound even without LogRetention.
	_, err := c.Store.PruneEventsOlderThan(time.Now().UTC().Add(-24 * time.Hour))
	return errors.Join(append(errs, err)...)
}

type logRetentionSignal struct {
	file, signal string
}

func (c LogRetentionController) reconcileRetention(ctx context.Context, res api.Resource, spec api.LogRetentionSpec, targetSpecs []api.LogRetentionTargetSpec, archives map[logRetentionSignal]int) error {
	// A plain expiry policy must never delete a row another policy is supposed
	// to archive. Multiple archive policies for the same signal are ambiguous.
	if len(spec.Sinks) > 0 {
		for _, target := range targetSpecs {
			for _, signal := range target.Signals {
				if archives[logRetentionSignal{filepath.Clean(target.File), signal}] > 1 {
					return fmt.Errorf("%s: multiple archive policies for %s", res.ID(), signal)
				}
			}
		}
	}
	var beforeDelete func(context.Context, string, []map[string]any) error
	if len(spec.Sinks) > 0 {
		archive, err := eventlog.NewArchive(c.Router, spec.Sinks)
		if err != nil {
			return fmt.Errorf("%s: %w", res.ID(), err)
		}
		defer archive.Close()
		beforeDelete = archive.EmitRecords
	}
	var total int64
	var targets []map[string]any
	for _, target := range targetSpecs {
		signals := target.Signals
		if beforeDelete == nil {
			signals = nil
			for _, signal := range target.Signals {
				if archives[logRetentionSignal{filepath.Clean(target.File), signal}] == 0 {
					signals = append(signals, signal)
				}
			}
		}
		if len(signals) == 0 {
			continue
		}
		duration, err := logstore.ParseRetention(target.Retention)
		if err != nil {
			return fmt.Errorf("%s retention %q: %w", res.ID(), target.Retention, err)
		}
		retentionTarget := logstore.RetentionTarget{File: target.File, Retention: duration, Signals: signals, BeforeDelete: beforeDelete}
		result, err := logstore.ApplyRetention(ctx, retentionTarget, spec.Vacuum)
		if err != nil {
			return err
		}
		total += result.Deleted
		targets = append(targets, map[string]any{"file": result.File, "deleted": result.Deleted, "skipped": result.Skipped})
	}
	now := time.Now().UTC()
	status := map[string]any{
		"phase":     "Applied",
		"lastRunAt": now.Format(time.RFC3339Nano),
		"targets":   targets,
		"deleted":   total,
	}
	if err := c.Store.SaveObjectStatus(api.SystemAPIVersion, "LogRetention", res.Metadata.Name, status); err != nil {
		return err
	}
	if total > 0 && c.Bus != nil {
		event := daemonapi.NewEvent(daemonapi.DaemonRef{Name: "routerd", Kind: "routerd", Instance: "controller"}, "routerd.log.retention.applied", daemonapi.SeverityInfo)
		event.Resource = &daemonapi.ResourceRef{APIVersion: api.SystemAPIVersion, Kind: "LogRetention", Name: res.Metadata.Name}
		event.Attributes = map[string]string{"deleted": fmt.Sprintf("%d", total)}
		if err := c.Bus.Publish(ctx, event); err != nil {
			return err
		}
	}
	return nil
}

func logRetentionTargets(router *api.Router, spec api.LogRetentionSpec, statePath string) []api.LogRetentionTargetSpec {
	signals := spec.Signals
	if len(signals) == 0 {
		signals = []string{"events", "accessLogs", "pluginRuns", "dnsQueries", "trafficFlows", "firewallEvents", "dhcpFingerprints"}
	}
	byFile := map[string]int{}
	var out []api.LogRetentionTargetSpec
	for _, signal := range signals {
		for _, file := range logRetentionSignalFiles(router, signal, statePath) {
			if i, ok := byFile[file]; ok {
				out[i].Signals = append(out[i].Signals, signal)
				continue
			}
			byFile[file] = len(out)
			out = append(out, api.LogRetentionTargetSpec{File: file, Retention: spec.Retention, Signals: []string{signal}})
		}
	}
	return out
}

func logRetentionSignalFiles(router *api.Router, signal, statePath string) []string {
	defaults, _ := platform.Current()
	switch signal {
	case "events", "accessLogs", "pluginRuns":
		return []string{statePath}
	case "dnsQueries":
		return logstore.DNSQueryPaths(router, defaults.StateDir+"/dns-queries.db")
	case "trafficFlows":
		return []string{logstore.TrafficFlowPath(router, defaults.StateDir+"/traffic-flows.db")}
	case "firewallEvents":
		return []string{logstore.FirewallPath(router, defaults.FirewallLogFile())}
	case "dhcpFingerprints":
		return []string{defaults.StateDir + "/dhcp-fingerprints.db"}
	default:
		return nil
	}
}

func retentionDue(status map[string]any, schedule string) bool {
	lastAttempt, _ := status["lastAttemptAt"].(string)
	if attempted, err := time.Parse(time.RFC3339Nano, lastAttempt); err == nil && time.Since(attempted) < logRetentionInterval {
		return false
	}
	last, _ := status["lastRunAt"].(string)
	if last == "" {
		return true
	}
	parsed, err := time.Parse(time.RFC3339Nano, last)
	if err != nil {
		return true
	}
	switch schedule {
	case "", "daily":
		return time.Since(parsed) >= 23*time.Hour
	default:
		return true
	}
}
