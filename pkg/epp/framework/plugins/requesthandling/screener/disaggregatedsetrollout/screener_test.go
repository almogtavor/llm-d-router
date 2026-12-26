/*
Copyright 2026 The llm-d Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package disaggregatedsetrollout

import (
	"slices"
	"testing"

	fwkdl "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
)

// The old revision lost every decode Pod mid-rollout, so admission must not count its two idle prefill Pods.
func TestServedEndpointsLeavesOutUncoveredRevision(t *testing.T) {
	screener := newTestScreener(validConfig())
	seedCounts(t, screener, map[string]map[string]int{"old": {"prefill": 2}, "new": {"prefill": 1, "decode": 1}})
	ep := func(name, revision string) fwkdl.Endpoint {
		return fwkdl.NewEndpoint(&fwkdl.EndpointMetadata{Name: name, Labels: revLabels(revision)}, nil)
	}
	endpoints := []fwkdl.Endpoint{ep("old-p0", "old"), ep("old-p1", "old"), ep("new-p0", "new"), ep("unlabeled", ""), nil}

	// ServedEndpoints compacts its argument in place, so each call gets a clone.
	got := screener.ServedEndpoints(slices.Clone(endpoints))
	if len(got) != 1 || got[0].GetMetadata().Name != "new-p0" {
		t.Fatalf("want only new-p0, got %v", got)
	}

	cfg := validConfig()
	cfg.RevisionGating = &RevisionGating{Mode: GatingModeDisabled}
	if got := newTestScreener(cfg).ServedEndpoints(slices.Clone(endpoints)); len(got) != len(endpoints) {
		t.Fatalf("without gating every endpoint is served, got %d of %d", len(got), len(endpoints))
	}

	// Outside a rollout every endpoint is served: the same backing array comes back with no allocation.
	served := []fwkdl.Endpoint{ep("new-p0", "new"), ep("new-d0", "new")}
	if got := screener.ServedEndpoints(served); len(got) != 2 || &got[0] != &served[0] {
		t.Fatalf("want both endpoints in the same slice, got %v", got)
	}
	if allocs := testing.AllocsPerRun(100, func() { screener.ServedEndpoints(served) }); allocs != 0 {
		t.Fatalf("want no allocation, got %v", allocs)
	}

	// No revision covers the required roles, so nothing is served.
	uncovered := newTestScreener(validConfig())
	seedCounts(t, uncovered, map[string]map[string]int{"old": {"prefill": 2}})
	if got := uncovered.ServedEndpoints(slices.Clone(endpoints)); len(got) != 0 {
		t.Fatalf("want no endpoints, got %v", got)
	}
}
