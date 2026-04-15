package readiness

import (
	"context"

	"k8s.io/client-go/dynamic"
)

// CohortBalanceCheck assesses per-cohort member queue balance and borrowing patterns.
// This check is tuning-specific.
type CohortBalanceCheck struct{}

func (ch *CohortBalanceCheck) Name() string { return "cohort_balance" }

func (ch *CohortBalanceCheck) Run(ctx context.Context, c dynamic.Interface, current, target string) (map[string]any, error) {
	data := map[string]any{}

	cqs, err := ListResources(ctx, c, GVRClusterQueue, "")
	if err != nil {
		return data, err
	}

	// Group ClusterQueues by cohort
	type cohortInfo struct {
		memberQueues  []string
		nominalQuotas map[string]float64 // resource -> total nominal
		usedQuotas    map[string]float64 // resource -> total used
		borrowing     []map[string]any
		lendingLimits []map[string]any
	}

	cohorts := map[string]*cohortInfo{}

	for _, cq := range cqs {
		cohortName := NestedString(cq.Object, "spec", "cohort")
		if cohortName == "" {
			continue
		}
		cqName := cq.GetName()

		if _, exists := cohorts[cohortName]; !exists {
			cohorts[cohortName] = &cohortInfo{
				nominalQuotas: map[string]float64{},
				usedQuotas:    map[string]float64{},
			}
		}
		cohort := cohorts[cohortName]
		cohort.memberQueues = append(cohort.memberQueues, cqName)

		// Aggregate nominal quotas from spec
		resourceGroups := NestedSlice(cq.Object, "spec", "resourceGroups")
		for _, rg := range resourceGroups {
			rgMap, ok := rg.(map[string]interface{})
			if !ok {
				continue
			}
			flavorsList := NestedSlice(rgMap, "flavors")
			for _, fl := range flavorsList {
				flMap, ok := fl.(map[string]interface{})
				if !ok {
					continue
				}
				resources := NestedSlice(flMap, "resources")
				for _, res := range resources {
					resMap, ok := res.(map[string]interface{})
					if !ok {
						continue
					}
					resName := NestedString(resMap, "name")
					nominalStr := NestedString(resMap, "nominalQuota")
					nominal := parseResourceQuantity(nominalStr)
					cohort.nominalQuotas[resName] += nominal

					// Check lending limits
					lendingLimitStr := NestedString(resMap, "lendingLimit")
					if lendingLimitStr != "" {
						cohort.lendingLimits = append(cohort.lendingLimits, map[string]any{
							"queue":         cqName,
							"resource":      resName,
							"lending_limit": lendingLimitStr,
						})
					}
				}
			}
		}

		// Aggregate usage and borrowing from status
		flavorsReservation := NestedSlice(cq.Object, "status", "flavorsReservation")
		for _, fr := range flavorsReservation {
			frMap, ok := fr.(map[string]interface{})
			if !ok {
				continue
			}
			resources := NestedSlice(frMap, "resources")
			for _, res := range resources {
				resMap, ok := res.(map[string]interface{})
				if !ok {
					continue
				}
				resName := NestedString(resMap, "name")
				totalStr := NestedString(resMap, "total")
				borrowedStr := NestedString(resMap, "borrowed")
				total := parseResourceQuantity(totalStr)
				borrowed := parseResourceQuantity(borrowedStr)

				cohort.usedQuotas[resName] += total

				if borrowed > 0 {
					cohort.borrowing = append(cohort.borrowing, map[string]any{
						"queue":    cqName,
						"resource": resName,
						"amount":   borrowedStr,
					})
				}
			}
		}
	}

	totalCohorts := len(cohorts)
	cohortsWithBorrowing := 0
	imbalancedCohorts := 0

	cohortList := make([]map[string]any, 0, len(cohorts))
	for name, cohort := range cohorts {
		if len(cohort.borrowing) > 0 {
			cohortsWithBorrowing++
		}

		// Detect imbalance: if any queue in the cohort has >80% of total usage
		// This is a simplified heuristic
		if len(cohort.memberQueues) > 1 {
			// We'd need per-queue usage for true imbalance detection,
			// but for now we flag cohorts where borrowing is active
			// as potentially imbalanced
			if len(cohort.borrowing) > 2 {
				imbalancedCohorts++
			}
		}

		cohortData := map[string]any{
			"name":               name,
			"member_queues":      cohort.memberQueues,
			"total_nominal_quota": cohort.nominalQuotas,
			"total_used":         cohort.usedQuotas,
		}
		if len(cohort.borrowing) > 0 {
			cohortData["borrowing"] = cohort.borrowing
		}
		if len(cohort.lendingLimits) > 0 {
			cohortData["lending_limits"] = cohort.lendingLimits
		}

		cohortList = append(cohortList, cohortData)
	}

	data["cohorts"] = cohortList
	data["summary"] = map[string]any{
		"total_cohorts":          totalCohorts,
		"cohorts_with_borrowing": cohortsWithBorrowing,
		"imbalanced_cohorts":     imbalancedCohorts,
	}

	return data, nil
}
