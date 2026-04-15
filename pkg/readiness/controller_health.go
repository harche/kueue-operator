package readiness

import (
	"context"
	"fmt"

	"k8s.io/client-go/dynamic"
)

// ControllerHealthCheck assesses the Kueue controller manager pod health.
type ControllerHealthCheck struct{}

func (ch *ControllerHealthCheck) Name() string { return "controller_health" }

func (ch *ControllerHealthCheck) Run(ctx context.Context, c dynamic.Interface, current, target string) (map[string]any, error) {
	data := map[string]any{}
	var errors []map[string]any

	// Get the controller manager deployment
	deploy, err := GetNamespacedResource(ctx, c, GVRDeployment, KueueOperatorNamespace, KueueControllerManagerName)
	if err != nil {
		return data, fmt.Errorf("failed to get deployment %s/%s: %v", KueueOperatorNamespace, KueueControllerManagerName, err)
	}

	replicas := NestedInt64(deploy.Object, "spec", "replicas")
	readyReplicas := NestedInt64(deploy.Object, "status", "readyReplicas")
	availableReplicas := NestedInt64(deploy.Object, "status", "availableReplicas")
	conditions := GetConditions(deploy)

	deployData := map[string]any{
		"name":               KueueControllerManagerName,
		"replicas":           replicas,
		"ready_replicas":     readyReplicas,
		"available_replicas": availableReplicas,
		"conditions":         conditions,
	}
	data["deployment"] = deployData

	// List controller pods
	pods, err := ListNamespacedResources(ctx, c, GVRPod, KueueOperatorNamespace, "control-plane=controller-manager")
	if err != nil {
		SectionError(&errors, "pods", err)
	} else {
		podList := make([]map[string]any, 0, len(pods))
		totalRestarts := int64(0)
		readyPods := 0
		highRestartPods := 0

		for _, pod := range pods {
			phase := NestedString(pod.Object, "status", "phase")
			containerStatuses := NestedSlice(pod.Object, "status", "containerStatuses")

			podRestarts := int64(0)
			podReady := true
			csData := make([]map[string]any, 0, len(containerStatuses))

			for _, raw := range containerStatuses {
				cs, ok := raw.(map[string]interface{})
				if !ok {
					continue
				}
				name := NestedString(cs, "name")
				ready := NestedBool(cs, "ready")
				restarts := NestedInt64(cs, "restartCount")
				podRestarts += restarts
				if !ready {
					podReady = false
				}
				csData = append(csData, map[string]any{
					"name":          name,
					"ready":         ready,
					"restart_count": restarts,
				})
			}

			totalRestarts += podRestarts
			if podReady && phase == "Running" {
				readyPods++
			}
			if podRestarts > 5 {
				highRestartPods++
			}

			podList = append(podList, map[string]any{
				"name":               pod.GetName(),
				"phase":              phase,
				"ready":              podReady,
				"restart_count":      podRestarts,
				"container_statuses": csData,
			})
		}

		data["pods"] = podList
		data["summary"] = map[string]any{
			"deployment_available": availableReplicas > 0,
			"total_pods":          len(pods),
			"ready_pods":          readyPods,
			"total_restarts":      totalRestarts,
			"high_restart_pods":   highRestartPods,
		}
	}

	if len(errors) > 0 {
		data["errors"] = errors
	}

	return data, nil
}
