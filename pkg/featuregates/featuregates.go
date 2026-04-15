package featuregates

import "os"

// LightspeedProposalsEnabled returns whether the LightspeedProposals feature is enabled.
// Controlled by the LIGHTSPEED_PROPOSALS_ENABLED env var.
// Default: false (off by default, enabled by setting to "true").
func LightspeedProposalsEnabled() bool {
	return os.Getenv("LIGHTSPEED_PROPOSALS_ENABLED") == "true"
}
