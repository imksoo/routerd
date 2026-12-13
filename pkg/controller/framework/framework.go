// SPDX-License-Identifier: BSD-3-Clause

package framework

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/imksoo/routerd/pkg/bus"
	"github.com/imksoo/routerd/pkg/daemonapi"
	"github.com/imksoo/routerd/pkg/lock"
	routerotel "github.com/imksoo/routerd/pkg/otel"
)

type EventBus interface {
	Subscribe(context.Context, bus.Subscription, int) (<-chan daemonapi.DaemonEvent, func())
}

type Observer interface {
	ControllerStarted(name string, interval time.Duration)
	ControllerReconciled(name, trigger string, interval, duration time.Duration, err error)
}

// ResourceObserver optionally augments Observer with the resource that
// triggered the reconcile. Observers that implement this interface receive the
// resource kind/name in addition to the trigger label.
type ResourceObserver interface {
	ControllerReconciledResource(name, trigger, resourceKind, resourceName string, interval, duration time.Duration, err error)
}

type Runner struct {
	Bus          EventBus
	MutationGate *sync.RWMutex
	Logger       *slog.Logger
	Interval     time.Duration
	Observer     Observer
}

type Controller struct {
	Name          string
	Subs          []bus.Subscription
	Every         time.Duration
	ReconcileFunc func(context.Context, daemonapi.DaemonEvent) error
	PeriodicFunc  func(context.Context) error
	// Background controllers run at a fixed interval outside the network mutation gate.
	// They do not subscribe to events or execute during bootstrap.
	Background bool
	// NextAfter returns an optional one-shot safety deadline. It is consulted
	// after every event/periodic reconciliation and never lengthens Every.
	NextAfter func() time.Duration
}

func (c Controller) Reconcile(ctx context.Context, event daemonapi.DaemonEvent) error {
	if c.ReconcileFunc != nil {
		return c.ReconcileFunc(ctx, event)
	}
	if c.PeriodicFunc != nil {
		return c.PeriodicFunc(ctx)
	}
	return nil
}

func (c Controller) PeriodicReconcile(ctx context.Context) error {
	if c.PeriodicFunc != nil {
		return c.PeriodicFunc(ctx)
	}
	if c.ReconcileFunc != nil {
		return c.ReconcileFunc(ctx, daemonapi.NewEvent(daemonapi.DaemonRef{Name: "routerd", Kind: "routerd", Instance: "event-loop"}, "routerd.controller.periodic", daemonapi.SeverityDebug))
	}
	return nil
}

// Run handles events and timers after Bootstrap has reconciled this generation.
func (r Runner) Run(ctx context.Context, controllers ...Controller) error {
	if r.Bus == nil {
		return fmt.Errorf("bus is required")
	}
	interval := r.Interval
	if interval == 0 {
		interval = 5 * time.Minute
	}
	logger := r.Logger
	if logger == nil {
		logger = slog.Default()
	}
	locker := lock.NewResourceLocker()

	var wg sync.WaitGroup
	var cancels []func()
	for _, controller := range controllers {
		subs := controller.Subs
		if controller.Background {
			subs = nil
		} else if len(subs) == 0 {
			subs = []bus.Subscription{{Topics: []string{"routerd.resource.status.changed", "routerd.controller.bootstrap"}}}
		}
		var events chan daemonapi.DaemonEvent
		if len(subs) != 0 {
			events = make(chan daemonapi.DaemonEvent, 64)
		}
		for _, sub := range subs {
			subEvents, cancel := r.Bus.Subscribe(ctx, sub, 64)
			cancels = append(cancels, cancel)
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case event, ok := <-subEvents:
						if !ok {
							return
						}
						select {
						case events <- event:
						case <-ctx.Done():
							return
						}
					case <-ctx.Done():
						return
					}
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			runController(ctx, logger, locker, r.MutationGate, r.Observer, controllerInterval(controller, interval), controller, events)
		}()
	}
	<-ctx.Done()
	for _, cancel := range cancels {
		cancel()
	}
	wg.Wait()
	return ctx.Err()
}

// Bootstrap synchronously enters each foreground controller once. Reconcile failures are
// logged by runLocked; Bootstrap returns only the context error.
func (r Runner) Bootstrap(ctx context.Context, controllers ...Controller) error {
	logger := r.Logger
	if logger == nil {
		logger = slog.Default()
	}
	locker := lock.NewResourceLocker()
	event := daemonapi.NewEvent(daemonapi.DaemonRef{Name: "routerd", Kind: "routerd", Instance: "event-loop"}, "routerd.controller.bootstrap", daemonapi.SeverityInfo)
	for _, controller := range controllers {
		if err := ctx.Err(); err != nil {
			return err
		}
		if controller.Background {
			continue
		}
		interval := controllerInterval(controller, r.Interval)
		runWithMutationGate(ctx, r.MutationGate, func() {
			runLocked(ctx, logger, locker, r.Observer, controller.Name+":bootstrap", controller.Name, "bootstrap", "", "", interval, func(runCtx context.Context) error {
				return controller.Reconcile(runCtx, event)
			})
		})
	}
	return ctx.Err()
}

func (r Runner) RunOnce(ctx context.Context, controllers ...Controller) error {
	if r.MutationGate != nil {
		r.MutationGate.Lock()
		defer r.MutationGate.Unlock()
	}
	interval := r.Interval
	if interval == 0 {
		interval = 5 * time.Minute
	}
	logger := r.Logger
	if logger == nil {
		logger = slog.Default()
	}
	locker := lock.NewResourceLocker()

	var errs []error
	for _, controller := range controllers {
		interval := controllerInterval(controller, interval)
		if r.Observer != nil {
			r.Observer.ControllerStarted(controller.Name, interval)
		}
		err := runLocked(ctx, logger, locker, r.Observer, controller.Name+":once", controller.Name, "once", "", "", interval, controller.PeriodicReconcile)
		if err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			errs = append(errs, ctx.Err())
			break
		}
	}
	return errors.Join(errs...)
}

func runController(ctx context.Context, logger *slog.Logger, locker *lock.ResourceLocker, gate *sync.RWMutex, observer Observer, interval time.Duration, controller Controller, events <-chan daemonapi.DaemonEvent) {
	intervals := []time.Duration{interval}
	if controller.Background {
		// A candidate generation starts while apply still owns the gate. A
		// rollback cancels it before releasing the gate. Wait for that decision,
		// then release the read lock before any archive I/O.
		if gate != nil {
			if !lockMutationGate(ctx, gate) {
				return
			}
			gate.RUnlock()
			gate = nil
		}
	} else {
		intervals = adaptiveReconcileIntervalsForMax(interval)
	}
	level := 0
	if observer != nil {
		observer.ControllerStarted(controller.Name, intervals[level])
	}
	if controller.Background {
		_ = runLocked(ctx, logger, locker, observer, controller.Name+":periodic", controller.Name, "periodic", "", "", interval, controller.PeriodicReconcile)
	}
	ticker := time.NewTicker(nextControllerInterval(controller, intervals[level]))
	defer ticker.Stop()
	for {
		select {
		case event, ok := <-events:
			if !ok {
				return
			}
			key := eventResourceKey(event)
			kind, name := eventResourceKindName(event)
			runWithMutationGate(ctx, gate, func() {
				runLocked(ctx, logger, locker, observer, key, controller.Name, event.Type, kind, name, intervals[level], func(runCtx context.Context) error {
					return controller.Reconcile(runCtx, event)
				})
			})
			level = 0
			ticker.Reset(nextControllerInterval(controller, intervals[level]))
		case <-ticker.C:
			nextLevel := level
			runWithMutationGate(ctx, gate, func() {
				_ = runLockedObservedInterval(ctx, logger, locker, observer, controller.Name+":periodic", controller.Name, "periodic", "", "", intervals[level], func(runErr error) time.Duration {
					nextLevel = nextAdaptiveReconcileLevel(level, runErr, len(intervals)-1)
					return intervals[nextLevel]
				}, controller.PeriodicReconcile)
			})
			level = nextLevel
			ticker.Reset(nextControllerInterval(controller, intervals[level]))
		case <-ctx.Done():
			return
		}
	}
}

func nextControllerInterval(controller Controller, fallback time.Duration) time.Duration {
	if controller.NextAfter == nil {
		return fallback
	}
	next := controller.NextAfter()
	if next <= 0 || next >= fallback {
		return fallback
	}
	// Avoid a zero-duration spin when the deadline races the producer update.
	if next < time.Millisecond {
		return time.Millisecond
	}
	return next
}

func runWithMutationGate(ctx context.Context, gate *sync.RWMutex, fn func()) {
	if gate != nil {
		if !lockMutationGate(ctx, gate) {
			return
		}
		defer gate.RUnlock()
	}
	fn()
}

func lockMutationGate(ctx context.Context, gate *sync.RWMutex) bool {
	for !gate.TryRLock() {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Millisecond):
		}
	}
	return true
}

func adaptiveReconcileIntervalsForMax(maxInterval time.Duration) []time.Duration {
	base := []time.Duration{time.Second, 3 * time.Second, 7 * time.Second, 15 * time.Second, 31 * time.Second}
	if maxInterval <= 0 {
		return base
	}
	intervals := make([]time.Duration, 0, len(base))
	for _, interval := range base {
		if interval >= maxInterval {
			intervals = append(intervals, maxInterval)
			break
		}
		intervals = append(intervals, interval)
	}
	if maxInterval > base[len(base)-1] {
		intervals = append(intervals, maxInterval)
	}
	if len(intervals) == 0 {
		return []time.Duration{maxInterval}
	}
	return intervals
}

func nextAdaptiveReconcileLevel(current int, err error, maxLevel int) int {
	if err != nil {
		return 0
	}
	if current < maxLevel {
		return current + 1
	}
	return current
}

func controllerInterval(controller Controller, fallback time.Duration) time.Duration {
	if controller.Every > 0 {
		return controller.Every
	}
	return fallback
}

func runLocked(ctx context.Context, logger *slog.Logger, locker *lock.ResourceLocker, observer Observer, key, name, trigger, resourceKind, resourceName string, interval time.Duration, fn func(context.Context) error) error {
	return runLockedObservedInterval(ctx, logger, locker, observer, key, name, trigger, resourceKind, resourceName, interval, nil, fn)
}

// PanicError identifies a recovered reconcile or framework callback panic.
// The panic payload is deliberately neither retained nor wrapped: it may contain
// configuration or credentials and must not escape through errors or telemetry.
type PanicError struct {
	Controller string
	Stage      string
}

func (e *PanicError) Error() string {
	return fmt.Sprintf("controller %q panic recovered during %s", e.Controller, e.Stage)
}

func recoverControllerCall(ctx context.Context, name string, fn func(context.Context) error) (err error) {
	defer func() {
		if recover() != nil {
			err = &PanicError{Controller: name, Stage: "reconcile"}
		}
	}()
	return fn(ctx)
}

func runLockedObservedInterval(ctx context.Context, logger *slog.Logger, locker *lock.ResourceLocker, observer Observer, key, name, trigger, resourceKind, resourceName string, interval time.Duration, observedInterval func(error) time.Duration, fn func(context.Context) error) (err error) {
	unlock, err := locker.Lock(ctx, key)
	if err != nil {
		logger.Warn("controller lock skipped", "controller", name, "error", err)
		return err
	}
	defer unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	defer func() {
		if recover() != nil {
			// An observer or framework callback failed after reconcile. Preserve
			// any controller error, but do not notify the broken observer again.
			err = errors.Join(err, &PanicError{Controller: name, Stage: "framework"})
			logger.Error("controller framework panic recovered", "controller", name, "error", err)
		}
	}()
	start := time.Now()
	err = routerotel.Reconcile(ctx, name, trigger, interval, func(runCtx context.Context) error {
		return recoverControllerCall(runCtx, name, fn)
	})
	duration := time.Since(start)
	reportInterval := interval
	if observedInterval != nil {
		reportInterval = observedInterval(err)
	}
	if observer != nil {
		if resourceObserver, ok := observer.(ResourceObserver); ok {
			resourceObserver.ControllerReconciledResource(name, trigger, resourceKind, resourceName, reportInterval, duration, err)
		} else {
			observer.ControllerReconciled(name, trigger, reportInterval, duration, err)
		}
	}
	attrs := []any{"controller", name, "trigger", trigger, "duration", duration.String(), "interval", reportInterval.String()}
	if err != nil {
		logger.Warn("controller reconcile failed", append(attrs, "error", err)...)
		return err
	}
	if trigger == "bootstrap" {
		logger.Info("controller reconcile completed", attrs...)
		return nil
	}
	logger.Debug("controller reconcile completed", attrs...)
	return err
}

func eventResourceKey(event daemonapi.DaemonEvent) string {
	if event.Resource == nil {
		return event.Daemon.Kind + "/" + event.Daemon.Name
	}
	return event.Resource.APIVersion + "/" + event.Resource.Kind + "/" + event.Resource.Name
}

func eventResourceKindName(event daemonapi.DaemonEvent) (string, string) {
	if event.Resource == nil {
		return "", ""
	}
	return event.Resource.Kind, event.Resource.Name
}
