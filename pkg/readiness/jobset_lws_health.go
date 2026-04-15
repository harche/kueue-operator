package readiness

import (
	"context"

	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/klog/v2"
)

var (
	GVRJobSetOperator = schema.GroupVersionResource{Group: "operator.openshift.io", Version: "v1", Resource: "jobsets"}
	GVRLWSOperator    = schema.GroupVersionResource{Group: "operator.openshift.io", Version: "v1", Resource: "leaderworkersets"}
)

// JobSetLWSHealthCheck assesses the health of co-managed JobSet and LWS operators.
type JobSetLWSHealthCheck struct{}

func (ch *JobSetLWSHealthCheck) Name() string { return "jobset_lws_health" }

func (ch *JobSetLWSHealthCheck) Run(ctx context.Context, c dynamic.Interface, current, target string) (map[string]any, error) {
	data := map[string]any{}

	// Check which integrations are enabled from the Kueue CR
	kueueCR, err := GetResource(ctx, c, GVRKueue, "cluster")
	enabledFrameworks := map[string]bool{}
	if err != nil {
		klog.V(4).Infof("Could not read Kueue CR: %v", err)
	} else {
		frameworks := NestedSlice(kueueCR.Object, "spec", "config", "integrations", "frameworks")
		for _, f := range frameworks {
			if name, ok := f.(string); ok {
				enabledFrameworks[name] = true
			}
		}
	}

	integrated := 0
	healthy := 0
	unhealthy := 0

	// Check JobSet operator
	jobsetIntegrated := enabledFrameworks["JobSet"]
	jobsetData := map[string]any{"integrated": jobsetIntegrated}
	if jobsetIntegrated {
		integrated++
		obj, err := GetResource(ctx, c, GVRJobSetOperator, "cluster")
		if err != nil {
			klog.V(4).Infof("Could not read JobSet operator CR: %v", err)
			jobsetData["available"] = false
			jobsetData["error"] = err.Error()
			unhealthy++
		} else {
			conditions := GetConditions(obj)
			available := false
			if cond, ok := conditions[ConditionAvailable]; ok {
				available = cond.Status == ConditionTrue
			}
			jobsetData["available"] = available
			jobsetData["conditions"] = conditions
			if available {
				healthy++
			} else {
				unhealthy++
			}
		}
	}
	data["jobset"] = jobsetData

	// Check LWS operator
	lwsIntegrated := enabledFrameworks["LeaderWorkerSet"]
	lwsData := map[string]any{"integrated": lwsIntegrated}
	if lwsIntegrated {
		integrated++
		obj, err := GetResource(ctx, c, GVRLWSOperator, "cluster")
		if err != nil {
			klog.V(4).Infof("Could not read LWS operator CR: %v", err)
			lwsData["available"] = false
			lwsData["error"] = err.Error()
			unhealthy++
		} else {
			conditions := GetConditions(obj)
			available := false
			if cond, ok := conditions[ConditionAvailable]; ok {
				available = cond.Status == ConditionTrue
			}
			lwsData["available"] = available
			lwsData["conditions"] = conditions
			if available {
				healthy++
			} else {
				unhealthy++
			}
		}
	}
	data["lws"] = lwsData

	data["summary"] = map[string]any{
		"integrated_operators": integrated,
		"healthy_operators":    healthy,
		"unhealthy_operators":  unhealthy,
	}

	return data, nil
}
