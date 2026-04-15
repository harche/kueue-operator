package readiness

import (
	"context"
	"sort"
	"time"

	"k8s.io/client-go/dynamic"
)

// WorkloadStatusCheck assesses pending, admitted, and evicted workload states.
type WorkloadStatusCheck struct{}

func (ch *WorkloadStatusCheck) Name() string { return "workload_status" }

func (ch *WorkloadStatusCheck) Run(ctx context.Context, c dynamic.Interface, current, target string) (map[string]any, error) {
	data := map[string]any{}

	workloads, err := ListResources(ctx, c, GVRWorkload, "")
	if err != nil {
		return data, err
	}

	pending := 0
	admitted := 0
	finished := 0
	evicted := 0

	under1m := 0
	from1to5m := 0
	from5to30m := 0
	over30m := 0
	maxWait := float64(0)

	type pendingInfo struct {
		Name      string  `json:"name"`
		Namespace string  `json:"namespace"`
		Queue     string  `json:"queue"`
		WaitSecs  float64 `json:"wait_seconds"`
	}
	type evictedInfo struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
		Reason    string `json:"reason"`
		EvictedAt string `json:"evicted_at"`
	}

	var longPending []pendingInfo
	var recentlyEvicted []evictedInfo
	now := time.Now()

	for _, wl := range workloads {
		conditions := GetConditions(&wl)
		name := wl.GetName()
		namespace := wl.GetNamespace()
		queue := NestedString(wl.Object, "spec", "queueName")

		// Classify workload state
		if cond, ok := conditions["Finished"]; ok && cond.Status == ConditionTrue {
			finished++
			continue
		}

		if cond, ok := conditions["Evicted"]; ok && cond.Status == ConditionTrue {
			evicted++
			recentlyEvicted = append(recentlyEvicted, evictedInfo{
				Name:      name,
				Namespace: namespace,
				Reason:    cond.Reason,
				EvictedAt: cond.LastTransition,
			})
			continue
		}

		if cond, ok := conditions["Admitted"]; ok && cond.Status == ConditionTrue {
			admitted++
			continue
		}

		// Not finished, not evicted, not admitted — pending
		pending++

		// Calculate wait time from creation
		creationStr := wl.GetCreationTimestamp().Time.String()
		waitSecs := now.Sub(wl.GetCreationTimestamp().Time).Seconds()
		if waitSecs < 0 {
			waitSecs = 0
		}
		_ = creationStr

		if waitSecs > maxWait {
			maxWait = waitSecs
		}

		switch {
		case waitSecs < 60:
			under1m++
		case waitSecs < 300:
			from1to5m++
		case waitSecs < 1800:
			from5to30m++
		default:
			over30m++
		}

		longPending = append(longPending, pendingInfo{
			Name:      name,
			Namespace: namespace,
			Queue:     queue,
			WaitSecs:  waitSecs,
		})
	}

	// Sort and cap long-pending to top 10
	sort.Slice(longPending, func(i, j int) bool {
		return longPending[i].WaitSecs > longPending[j].WaitSecs
	})
	if len(longPending) > 10 {
		longPending = longPending[:10]
	}

	// Cap recently evicted to top 10
	if len(recentlyEvicted) > 10 {
		recentlyEvicted = recentlyEvicted[:10]
	}

	data["by_state"] = map[string]any{
		"pending":  pending,
		"admitted": admitted,
		"finished": finished,
		"evicted":  evicted,
	}

	data["wait_time_distribution"] = map[string]any{
		"under_1m":   under1m,
		"1m_to_5m":   from1to5m,
		"5m_to_30m":  from5to30m,
		"over_30m":   over30m,
	}

	data["long_pending"] = longPending
	data["recently_evicted"] = recentlyEvicted

	data["summary"] = map[string]any{
		"total_active":      pending + admitted,
		"pending":           pending,
		"admitted":          admitted,
		"evicted_last_hour": evicted,
		"max_wait_seconds":  maxWait,
	}

	return data, nil
}
