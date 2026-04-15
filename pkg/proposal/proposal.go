package proposal

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/klog/v2"
)

var lightspeedProposalGVR = schema.GroupVersionResource{
	Group:    "ols.openshift.io",
	Version:  "v1alpha1",
	Resource: "lightspeedproposals",
}

// Config holds configuration for proposal creation.
type Config struct {
	Namespace       string
	UpgradeWorkflow string
	TuningWorkflow  string
	UpgradePromptCM string
	TuningPromptCM  string
}

// DefaultConfig returns the default configuration, checking env vars for overrides.
func DefaultConfig() Config {
	return Config{
		Namespace:       envOrDefault("LIGHTSPEED_PROPOSAL_NAMESPACE", "openshift-lightspeed"),
		UpgradeWorkflow: envOrDefault("LIGHTSPEED_UPGRADE_WORKFLOW", "kueue-upgrade-advisory"),
		TuningWorkflow:  envOrDefault("LIGHTSPEED_TUNING_WORKFLOW", "kueue-tuning-advisory"),
		UpgradePromptCM: envOrDefault("LIGHTSPEED_UPGRADE_PROMPT_CM", "kueue-upgrade-advisory-prompt"),
		TuningPromptCM:  envOrDefault("LIGHTSPEED_TUNING_PROMPT_CM", "kueue-tuning-advisory-prompt"),
	}
}

// Creator creates LightspeedProposal CRs for Kueue.
type Creator struct {
	client dynamic.Interface
	config Config
}

// NewCreator returns a new proposal Creator.
func NewCreator(client dynamic.Interface, config Config) *Creator {
	return &Creator{
		client: client,
		config: config,
	}
}

// MaybeCreateUpgradeProposal creates a proposal if a Kueue operand upgrade is available.
// Errors are logged but never returned — proposal creation must never block the operator.
func (c *Creator) MaybeCreateUpgradeProposal(ctx context.Context, currentVersion, targetVersion, readinessJSON string) {
	if currentVersion == "" || targetVersion == "" || currentVersion == targetVersion {
		return
	}

	name := upgradeProposalName(currentVersion, targetVersion)

	// Check if proposal already exists
	_, err := c.client.Resource(lightspeedProposalGVR).Namespace(c.config.Namespace).Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		klog.V(4).Infof("LightspeedProposal %s/%s already exists, skipping", c.config.Namespace, name)
		return
	}
	if !isNoMatchError(err) && !errors.IsNotFound(err) {
		if isNoMatchError(err) {
			klog.V(4).Infof("LightspeedProposal CRD not found, skipping proposal creation")
			return
		}
		klog.Warningf("Failed to check LightspeedProposal %s/%s: %v", c.config.Namespace, name, err)
		return
	}

	// Read the system prompt from the ConfigMap
	systemPrompt := c.readSystemPrompt(ctx, c.config.UpgradePromptCM)

	request := buildUpgradeRequest(systemPrompt, currentVersion, targetVersion, readinessJSON)

	if err := c.createProposal(ctx, name, c.config.UpgradeWorkflow, request, map[string]string{
		"ols.openshift.io/source":          "kueue-operator",
		"ols.openshift.io/proposal-type":   "upgrade",
		"ols.openshift.io/current-version": sanitize(currentVersion),
		"ols.openshift.io/target-version":  sanitize(targetVersion),
	}); err != nil {
		if isNoMatchError(err) {
			klog.V(4).Infof("LightspeedProposal CRD not found, skipping proposal creation")
			return
		}
		klog.Warningf("Failed to create LightspeedProposal %s/%s: %v", c.config.Namespace, name, err)
		return
	}

	klog.Infof("Created LightspeedProposal %s/%s for Kueue upgrade %s -> %s",
		c.config.Namespace, name, currentVersion, targetVersion)
}

// MaybeCreateTuningProposal creates a proposal for operational tuning recommendations.
// Deduplication: skips if a tuning proposal with the same state hash exists, or if
// any tuning proposal was created in the last 24 hours.
func (c *Creator) MaybeCreateTuningProposal(ctx context.Context, operandVersion, readinessJSON string) {
	// Check if any tuning proposal exists from the last 24 hours
	if c.recentTuningProposalExists(ctx) {
		klog.V(4).Infof("Recent tuning proposal exists, skipping")
		return
	}

	// Generate a deterministic name based on a hash of the readiness state
	stateHash := computeStateHash(readinessJSON)
	name := fmt.Sprintf("kueue-tuning-%s", stateHash)

	// Check if this exact proposal already exists
	_, err := c.client.Resource(lightspeedProposalGVR).Namespace(c.config.Namespace).Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		klog.V(4).Infof("LightspeedProposal %s/%s already exists, skipping", c.config.Namespace, name)
		return
	}
	if !errors.IsNotFound(err) {
		if isNoMatchError(err) {
			klog.V(4).Infof("LightspeedProposal CRD not found, skipping proposal creation")
			return
		}
		klog.Warningf("Failed to check LightspeedProposal %s/%s: %v", c.config.Namespace, name, err)
		return
	}

	systemPrompt := c.readSystemPrompt(ctx, c.config.TuningPromptCM)

	request := buildTuningRequest(systemPrompt, operandVersion, readinessJSON)

	if err := c.createProposal(ctx, name, c.config.TuningWorkflow, request, map[string]string{
		"ols.openshift.io/source":          "kueue-operator",
		"ols.openshift.io/proposal-type":   "tuning",
		"ols.openshift.io/operand-version": sanitize(operandVersion),
	}); err != nil {
		if isNoMatchError(err) {
			klog.V(4).Infof("LightspeedProposal CRD not found, skipping proposal creation")
			return
		}
		klog.Warningf("Failed to create LightspeedProposal %s/%s: %v", c.config.Namespace, name, err)
		return
	}

	klog.Infof("Created LightspeedProposal %s/%s for Kueue operational tuning",
		c.config.Namespace, name)
}

var configMapGVR = schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}

func (c *Creator) readSystemPrompt(ctx context.Context, configMapName string) string {
	if configMapName == "" {
		return ""
	}
	obj, err := c.client.Resource(configMapGVR).Namespace(c.config.Namespace).Get(ctx, configMapName, metav1.GetOptions{})
	if err != nil {
		klog.V(4).Infof("Could not read system prompt ConfigMap %s/%s: %v", c.config.Namespace, configMapName, err)
		return ""
	}
	data, _, _ := unstructured.NestedMap(obj.Object, "data")
	if prompt, ok := data["prompt"].(string); ok {
		return prompt
	}
	return ""
}

func buildUpgradeRequest(systemPrompt, current, target, readinessJSON string) string {
	var b strings.Builder

	if systemPrompt != "" {
		b.WriteString(systemPrompt)
		b.WriteString("\n\n---\n\n")
	}

	fmt.Fprintf(&b, "Current Kueue operand version: %s\n", current)
	fmt.Fprintf(&b, "Target Kueue operand version: %s\n", target)
	b.WriteString("\n")

	if readinessJSON != "" {
		b.WriteString("## Cluster Readiness Data\n\n")
		b.WriteString("```json\n")
		b.WriteString(readinessJSON)
		b.WriteString("\n```\n")
	}

	return b.String()
}

func buildTuningRequest(systemPrompt, operandVersion, readinessJSON string) string {
	var b strings.Builder

	if systemPrompt != "" {
		b.WriteString(systemPrompt)
		b.WriteString("\n\n---\n\n")
	}

	fmt.Fprintf(&b, "Kueue operand version: %s\n", operandVersion)
	b.WriteString("Proposal type: operational tuning\n\n")

	if readinessJSON != "" {
		b.WriteString("## Kueue Operational Data\n\n")
		b.WriteString("```json\n")
		b.WriteString(readinessJSON)
		b.WriteString("\n```\n")
	}

	return b.String()
}

func (c *Creator) createProposal(ctx context.Context, name, workflow, request string, labels map[string]string) error {
	labelIface := make(map[string]interface{}, len(labels))
	for k, v := range labels {
		labelIface[k] = v
	}

	proposal := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "ols.openshift.io/v1alpha1",
			"kind":       "LightspeedProposal",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": c.config.Namespace,
				"labels":    labelIface,
			},
			"spec": map[string]interface{}{
				"workflow":    workflow,
				"request":     request,
				"maxAttempts": int64(2),
			},
		},
	}
	_, err := c.client.Resource(lightspeedProposalGVR).Namespace(c.config.Namespace).Create(ctx, proposal, metav1.CreateOptions{})
	return err
}

func (c *Creator) recentTuningProposalExists(ctx context.Context) bool {
	opts := metav1.ListOptions{
		LabelSelector: "ols.openshift.io/source=kueue-operator,ols.openshift.io/proposal-type=tuning",
	}
	list, err := c.client.Resource(lightspeedProposalGVR).Namespace(c.config.Namespace).List(ctx, opts)
	if err != nil {
		klog.V(4).Infof("Could not list tuning proposals: %v", err)
		return false
	}

	cutoff := time.Now().Add(-24 * time.Hour)
	for _, item := range list.Items {
		created := item.GetCreationTimestamp().Time
		if created.After(cutoff) {
			return true
		}
	}
	return false
}

// upgradeProposalName generates a deterministic name from the version pair.
func upgradeProposalName(current, target string) string {
	return fmt.Sprintf("kueue-upgrade-%s-to-%s", sanitize(current), sanitize(target))
}

// computeStateHash returns a short hash of the readiness JSON for deduplication.
func computeStateHash(readinessJSON string) string {
	h := sha256.Sum256([]byte(readinessJSON))
	return fmt.Sprintf("%x", h[:8])
}

// sanitize converts a version string into a valid DNS-1035 label component.
func sanitize(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, ".", "-")
	s = strings.ReplaceAll(s, " ", "-")
	if len(s) > 20 {
		s = s[:20]
	}
	return strings.TrimRight(s, "-")
}

func isNoMatchError(err error) bool {
	return meta.IsNoMatchError(err) || errors.IsNotFound(err)
}

func envOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
