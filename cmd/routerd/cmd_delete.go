// SPDX-License-Identifier: BSD-3-Clause

package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/imksoo/routerd/cmd/internal/kindalias"
	"github.com/imksoo/routerd/pkg/api"
	routerstate "github.com/imksoo/routerd/pkg/state"
)

type deleteTarget struct {
	APIVersion string
	Kind       string
	Name       string
}

func deleteTargetFromArg(arg string) (deleteTarget, error) {
	kind, name, ok := strings.Cut(arg, "/")
	if !ok || kind == "" || name == "" {
		return deleteTarget{}, fmt.Errorf("invalid delete target %q, want <kind>/<name>", arg)
	}
	canonical := canonicalResourceKind(kind)
	apiVersion := apiVersionForKind(canonical)
	if apiVersion == "" {
		return deleteTarget{}, fmt.Errorf("unknown resource kind %q", kind)
	}
	return deleteTarget{APIVersion: apiVersion, Kind: canonical, Name: name}, nil
}

func forceDeleteTargetFromArg(arg, apiVersion string, store *routerstate.SQLiteStore) (deleteTarget, error) {
	kind, name, ok := strings.Cut(arg, "/")
	if !ok || kind == "" || name == "" {
		return deleteTarget{}, fmt.Errorf("invalid delete target %q, want <kind>/<name>", arg)
	}
	if strings.TrimSpace(apiVersion) != "" {
		return deleteTarget{APIVersion: strings.TrimSpace(apiVersion), Kind: kind, Name: name}, nil
	}
	if store == nil {
		return deleteTarget{}, errors.New("delete --force requires object status storage")
	}
	statuses, err := store.ListObjectStatuses()
	if err != nil {
		return deleteTarget{}, err
	}
	var matches []routerstate.ObjectStatus
	for _, status := range statuses {
		if status.Kind == kind && status.Name == name {
			matches = append(matches, status)
		}
	}
	if len(matches) == 0 {
		return deleteTarget{}, fmt.Errorf("unknown resource kind %q and no stale state row for %s/%s", kind, kind, name)
	}
	if len(matches) > 1 {
		var versions []string
		for _, match := range matches {
			versions = append(versions, match.APIVersion)
		}
		sort.Strings(versions)
		return deleteTarget{}, fmt.Errorf("delete --force target %s/%s is ambiguous; found apiVersions %s; rerun with --api-version <value>", kind, name, strings.Join(versions, ", "))
	}
	return deleteTarget{APIVersion: matches[0].APIVersion, Kind: kind, Name: name}, nil
}

func canonicalResourceKind(kind string) string {
	return kindalias.Resolve(kind, map[string]string{
		"resolver":       "DNSResolver",
		"sysctlprofile":  "SysctlProfile",
		"sysctlprofiles": "SysctlProfile",
		"package":        "Package",
		"packages":       "Package",
		"telemetry":      "Telemetry",
	})
}

func apiVersionForKind(kind string) string {
	switch kind {
	case "Inventory":
		return api.RouterAPIVersion
	case "ServiceUnit":
		return api.SystemAPIVersion
	case "Bridge", "VXLANSegment", "IPv4StaticRoute", "IPv6StaticRoute":
		return api.NetAPIVersion
	default:
		return api.ConfigAPIVersionForKind(kind)
	}
}
