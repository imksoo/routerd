// SPDX-License-Identifier: BSD-3-Clause

package chain

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/imksoo/routerd/internal/stringutil"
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
	}
	var policies []policy
	var errs []error
	// Every policy resolves a signal to the same files on this router.
	archives := map[string]int{}
	for _, resource := range c.Router.Spec.Resources {
		if resource.APIVersion != api.SystemAPIVersion || resource.Kind != "LogRetention" {
			continue
		}
		spec, err := resource.LogRetentionSpec()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if len(spec.Signals) == 0 {
			spec.Signals = []string{"events", "accessLogs", "pluginRuns", "dnsQueries", "trafficFlows", "firewallEvents", "dhcpFingerprints"}
		}
		policies = append(policies, policy{resource, spec})
		if len(spec.Sinks) > 0 {
			for _, signal := range stringutil.UniqueTrimmedSorted(spec.Signals) {
				archives[signal]++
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
		if err := c.reconcileRetention(ctx, policy.resource, policy.spec, archives, status); err != nil {
			errs = append(errs, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// The event journal enforces its age bound even without LogRetention.
	_, err := c.Store.PruneEventsOlderThan(time.Now().UTC().Add(-24 * time.Hour))
	return errors.Join(append(errs, err)...)
}

func (c LogRetentionController) reconcileRetention(ctx context.Context, res api.Resource, spec api.LogRetentionSpec, archives map[string]int, previous map[string]any) error {
	results, err := c.applyRetention(ctx, spec, archives)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var total int64
	var targets []map[string]any
	for _, result := range results {
		total += result.Deleted
		targets = append(targets, map[string]any{"file": result.File, "deleted": result.Deleted, "skipped": result.Skipped})
	}
	now := time.Now().UTC()
	status := map[string]any{"targets": targets, "deleted": total}
	if err != nil {
		err = fmt.Errorf("%s: %w", res.ID(), err)
		status["phase"] = "Error"
		status["reason"] = err.Error()
		status["lastAttemptAt"] = now.Format(time.RFC3339Nano)
		if last, ok := previous["lastRunAt"]; ok {
			status["lastRunAt"] = last
		}
		return errors.Join(err, c.Store.SaveObjectStatus(api.SystemAPIVersion, "LogRetention", res.Metadata.Name, status))
	}
	status["phase"] = "Applied"
	status["lastRunAt"] = now.Format(time.RFC3339Nano)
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

func (c LogRetentionController) applyRetention(ctx context.Context, spec api.LogRetentionSpec, archives map[string]int) ([]logstore.RetentionResult, error) {
	duration, err := logstore.ParseRetention(spec.Retention)
	if err != nil {
		return nil, err
	}
	var archive *eventlog.Logger
	if len(spec.Sinks) > 0 {
		archive, err = eventlog.NewArchive(c.Router, spec.Sinks)
		if err != nil {
			return nil, err
		}
		defer archive.Close()
	}
	// Resolve all conflicts before touching any file. A plain expiry policy
	// cannot delete rows reserved for another policy, including a failed one.
	var targets []logstore.RetentionTarget
	byFile := map[string]int{}
	for _, signal := range spec.Signals {
		if archive == nil && archives[signal] > 0 {
			continue
		}
		if archives[signal] > 1 {
			return nil, fmt.Errorf("multiple archive policies for %s", signal)
		}
		for _, file := range logRetentionSignalFiles(c.Router, signal, c.StatePath) {
			i, ok := byFile[file]
			if !ok {
				i = len(targets)
				byFile[file] = i
				targets = append(targets, logstore.RetentionTarget{File: file, Retention: duration})
			}
			if !slices.Contains(targets[i].Signals, signal) {
				targets[i].Signals = append(targets[i].Signals, signal)
			}
		}
	}
	var results []logstore.RetentionResult
	for _, target := range targets {
		if archive != nil {
			target.BeforeDelete = archive.EmitRecords
		}
		result, err := logstore.ApplyRetention(ctx, target, spec.Vacuum)
		results = append(results, result)
		if err != nil {
			return results, err
		}
	}
	return results, nil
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
