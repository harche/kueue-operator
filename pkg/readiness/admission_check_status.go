package readiness

import (
	"context"

	"k8s.io/client-go/dynamic"
)

// AdmissionCheckStatusCheck assesses AdmissionCheck health.
type AdmissionCheckStatusCheck struct{}

func (ch *AdmissionCheckStatusCheck) Name() string { return "admission_check_status" }

func (ch *AdmissionCheckStatusCheck) Run(ctx context.Context, c dynamic.Interface, current, target string) (map[string]any, error) {
	data := map[string]any{}

	checks, err := ListResources(ctx, c, GVRAdmissionCheck, "")
	if err != nil {
		return data, err
	}

	totalChecks := len(checks)
	activeChecks := 0
	inactiveChecks := 0

	checkList := make([]map[string]any, 0, len(checks))
	for _, ac := range checks {
		name := ac.GetName()
		controller := NestedString(ac.Object, "spec", "controllerName")
		conditions := GetConditions(&ac)

		active := false
		if cond, ok := conditions[ConditionActive]; ok {
			active = cond.Status == ConditionTrue
		}

		if active {
			activeChecks++
		} else {
			inactiveChecks++
		}

		checkList = append(checkList, map[string]any{
			"name":       name,
			"controller": controller,
			"active":     active,
			"conditions": conditions,
		})
	}

	data["admission_checks"] = checkList
	data["summary"] = map[string]any{
		"total_checks":   totalChecks,
		"active_checks":  activeChecks,
		"inactive_checks": inactiveChecks,
	}

	return data, nil
}
