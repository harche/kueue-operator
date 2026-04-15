package readiness

import (
	"context"
	"sort"
	"time"

	"k8s.io/client-go/dynamic"
)

// InflightWorkloadsCheck identifies admitted workloads that could be disrupted by a controller restart during upgrade.
// This check is upgrade-specific.
type InflightWorkloadsCheck struct{}

func (ch *InflightWorkloadsCheck) Name() string { return "inflight_workloads" }

func (ch *InflightWorkloadsCheck) Run(ctx context.Context, c dynamic.Interface, current, target string) (map[string]any, error) {
	data := map[string]any{}

	workloads, err := ListResources(ctx, c, GVRWorkload, "")
	if err != nil {
		return data, err
	}

	type admittedInfo struct {
		Name         string  `json:"name"`
		Namespace    string  `json:"namespace"`
		Queue        string  `json:"queue"`
		ClusterQueue string  `json:"cluster_queue"`
		AdmittedAt   string  `json:"admitted_at"`
		RunningSecs  float64 `json:"running_duration_seconds"`
	}

	var admittedWorkloads []admittedInfo
	now := time.Now()
	longRunningGt1h := 0

	for _, wl := range workloads {
		conditions := GetConditions(&wl)

		// Only include admitted workloads (not finished, not evicted)
		admittedCond, hasAdmitted := conditions["Admitted"]
		if !hasAdmitted || admittedCond.Status != ConditionTrue {
			continue
		}

		// Skip finished workloads
		if cond, ok := conditions["Finished"]; ok && cond.Status == ConditionTrue {
			continue
		}

		name := wl.GetName()
		namespace := wl.GetNamespace()
		queue := NestedString(wl.Object, "spec", "queueName")

		// Get cluster queue from admission status
		clusterQueue := NestedString(wl.Object, "status", "admission", "clusterQueue")

		// Calculate running duration from admission time
		admittedAt := admittedCond.LastTransition
		runningSecs := float64(0)
		if admittedAt != "" {
			t, err := time.Parse(time.RFC3339, admittedAt)
			if err == nil {
				runningSecs = now.Sub(t).Seconds()
				if runningSecs < 0 {
					runningSecs = 0
				}
			}
		}

		if runningSecs > 3600 {
			longRunningGt1h++
		}

		admittedWorkloads = append(admittedWorkloads, admittedInfo{
			Name:         name,
			Namespace:    namespace,
			Queue:        queue,
			ClusterQueue: clusterQueue,
			AdmittedAt:   admittedAt,
			RunningSecs:  runningSecs,
		})
	}

	// Sort by running duration descending
	sort.Slice(admittedWorkloads, func(i, j int) bool {
		return admittedWorkloads[i].RunningSecs > admittedWorkloads[j].RunningSecs
	})

	// Cap to top 20
	if len(admittedWorkloads) > 20 {
		admittedWorkloads = admittedWorkloads[:20]
	}

	totalInflight := len(admittedWorkloads)

	// Classify disruption risk
	risk := "low"
	if totalInflight > 50 || longRunningGt1h > 5 {
		risk = "high"
	} else if totalInflight > 20 || longRunningGt1h > 0 {
		risk = "medium"
	}

	data["admitted_workloads"] = admittedWorkloads
	data["summary"] = map[string]any{
		"total_inflight":      totalInflight,
		"long_running_gt_1h":  longRunningGt1h,
		"disruption_risk":     risk,
	}

	return data, nil
}
