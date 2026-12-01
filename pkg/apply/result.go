// SPDX-License-Identifier: BSD-3-Clause

package apply

import "time"

type Result struct {
	Generation int64            `json:"generation"`
	Timestamp  time.Time        `json:"timestamp"`
	Phase      string           `json:"phase"`
	Resources  []ResourceResult `json:"resources"`
	Warnings   []string         `json:"warnings,omitempty"`
}

type ResourceResult struct {
	ID        string            `json:"id"`
	Phase     string            `json:"phase"`
	Observed  map[string]string `json:"observed,omitempty"`
	Plan      []string          `json:"plan,omitempty"`
	Artifacts []ArtifactIntent  `json:"artifacts,omitempty"`
	Warnings  []string          `json:"warnings,omitempty"`
}

type ArtifactIntent struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Action    string `json:"action"`
	ApplyWith string `json:"applyWith,omitempty"`
}
