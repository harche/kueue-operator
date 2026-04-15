package readiness

import (
	"context"

	"k8s.io/client-go/dynamic"
)

// ClusterQueueStatusCheck assesses per-ClusterQueue status and usage.
type ClusterQueueStatusCheck struct{}

func (ch *ClusterQueueStatusCheck) Name() string { return "cluster_queue_status" }

func (ch *ClusterQueueStatusCheck) Run(ctx context.Context, c dynamic.Interface, current, target string) (map[string]any, error) {
	data := map[string]any{}

	cqs, err := ListResources(ctx, c, GVRClusterQueue, "")
	if err != nil {
		return data, err
	}

	totalQueues := len(cqs)
	activeQueues := 0
	stoppedQueues := 0
	totalPending := int64(0)
	totalAdmitted := int64(0)

	queueList := make([]map[string]any, 0, len(cqs))
	for _, cq := range cqs {
		name := cq.GetName()

		// Check if queue is stopped
		stopPolicy := NestedString(cq.Object, "spec", "stopPolicy")
		active := stopPolicy == "" || stopPolicy == "None"
		if active {
			activeQueues++
		} else {
			stoppedQueues++
		}

		pending := NestedInt64(cq.Object, "status", "pendingWorkloads")
		admitted := NestedInt64(cq.Object, "status", "admittedWorkloads")
		reserving := NestedInt64(cq.Object, "status", "reservingWorkloads")
		totalPending += pending
		totalAdmitted += admitted

		conditions := GetConditions(&cq)

		// Extract flavor reservation usage
		flavorsReservation := NestedSlice(cq.Object, "status", "flavorsReservation")
		flavorUsage := make([]map[string]any, 0, len(flavorsReservation))
		for _, raw := range flavorsReservation {
			fr, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			flavorName := NestedString(fr, "name")
			resources := NestedSlice(fr, "resources")
			resData := make([]map[string]any, 0, len(resources))
			for _, rr := range resources {
				res, ok := rr.(map[string]interface{})
				if !ok {
					continue
				}
				resData = append(resData, map[string]any{
					"name":     NestedString(res, "name"),
					"total":    NestedString(res, "total"),
					"borrowed": NestedString(res, "borrowed"),
				})
			}
			flavorUsage = append(flavorUsage, map[string]any{
				"name":      flavorName,
				"resources": resData,
			})
		}

		// Extract cohort
		cohort := NestedString(cq.Object, "spec", "cohort")

		queueData := map[string]any{
			"name":               name,
			"active":             active,
			"stop_policy":        stopPolicy,
			"pending_workloads":  pending,
			"admitted_workloads": admitted,
			"reserving_workloads": reserving,
			"cohort":             cohort,
			"conditions":         conditions,
		}
		if len(flavorUsage) > 0 {
			queueData["flavors_reservation"] = flavorUsage
		}

		queueList = append(queueList, queueData)
	}

	data["cluster_queues"] = queueList
	data["summary"] = map[string]any{
		"total_queues":   totalQueues,
		"active_queues":  activeQueues,
		"stopped_queues": stoppedQueues,
		"total_pending":  totalPending,
		"total_admitted": totalAdmitted,
	}

	return data, nil
}
