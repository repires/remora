// Package e2e houses end-to-end tests for remora.
//
// These tests exercise the full binary against a real bootc image
// when given a suitable base image and destination. The placeholder
// test below only verifies the package builds and runs — expand it
// with real layered-image scenarios vehicle programs should cover.
package e2e

import "testing"

// TestPlaceholderE2E is a minimal smoke test that the E2E package loads.
// It does not exercise the remora binary; real end-to-end scenarios
// (build a derived image, rebase, boot) belong here once CI can
// provision a VM or a bootable image target.
func TestPlaceholderE2E(t *testing.T) {
	t.Log("e2e package loads")
}
