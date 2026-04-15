package readiness

import (
	"context"
	"math"
	"strconv"
	"strings"

	"k8s.io/client-go/dynamic"
)

// ResourceFlavorUtilizationCheck assesses per-flavor resource usage vs quota.
type ResourceFlavorUtilizationCheck struct{}

func (ch *ResourceFlavorUtilizationCheck) Name() string { return "resource_flavor_utilization" }

func (ch *ResourceFlavorUtilizationCheck) Run(ctx context.Context, c dynamic.Interface, current, target string) (map[string]any, error) {
	data := map[string]any{}

	// List all ResourceFlavors
	flavors, err := ListResources(ctx, c, GVRResourceFlavor, "")
	if err != nil {
		return data, err
	}

	// List all ClusterQueues to compute per-flavor usage
	cqs, err := ListResources(ctx, c, GVRClusterQueue, "")
	if err != nil {
		return data, err
	}

	// Build a map of flavor -> quota and usage from ClusterQueues
	type resourceUsage struct {
		nominalQuota float64
		used         float64
	}
	// flavorName -> resourceName -> usage
	flavorQuotas := map[string]map[string]*resourceUsage{}
	flavorQueues := map[string][]string{}

	for _, cq := range cqs {
		cqName := cq.GetName()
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
				flavorName := NestedString(flMap, "name")
				if flavorName == "" {
					continue
				}

				if _, exists := flavorQuotas[flavorName]; !exists {
					flavorQuotas[flavorName] = map[string]*resourceUsage{}
				}
				flavorQueues[flavorName] = appendUnique(flavorQueues[flavorName], cqName)

				resources := NestedSlice(flMap, "resources")
				for _, res := range resources {
					resMap, ok := res.(map[string]interface{})
					if !ok {
						continue
					}
					resName := NestedString(resMap, "name")
					nominalStr := NestedString(resMap, "nominalQuota")
					nominal := parseResourceQuantity(nominalStr)

					if _, exists := flavorQuotas[flavorName][resName]; !exists {
						flavorQuotas[flavorName][resName] = &resourceUsage{}
					}
					flavorQuotas[flavorName][resName].nominalQuota += nominal
				}
			}
		}

		// Extract usage from status.flavorsReservation
		flavorsReservation := NestedSlice(cq.Object, "status", "flavorsReservation")
		for _, fr := range flavorsReservation {
			frMap, ok := fr.(map[string]interface{})
			if !ok {
				continue
			}
			flavorName := NestedString(frMap, "name")
			if flavorName == "" {
				continue
			}
			if _, exists := flavorQuotas[flavorName]; !exists {
				flavorQuotas[flavorName] = map[string]*resourceUsage{}
			}

			resources := NestedSlice(frMap, "resources")
			for _, res := range resources {
				resMap, ok := res.(map[string]interface{})
				if !ok {
					continue
				}
				resName := NestedString(resMap, "name")
				totalStr := NestedString(resMap, "total")
				total := parseResourceQuantity(totalStr)

				if _, exists := flavorQuotas[flavorName][resName]; !exists {
					flavorQuotas[flavorName][resName] = &resourceUsage{}
				}
				flavorQuotas[flavorName][resName].used += total
			}
		}
	}

	over80 := 0
	unused := 0

	flavorList := make([]map[string]any, 0, len(flavors))
	for _, flavor := range flavors {
		name := flavor.GetName()

		// Extract node labels
		nodeLabels := NestedMap(flavor.Object, "spec", "nodeLabels")
		labelMap := map[string]string{}
		for k, v := range nodeLabels {
			if s, ok := v.(string); ok {
				labelMap[k] = s
			}
		}

		queuesUsing := flavorQueues[name]
		if queuesUsing == nil {
			queuesUsing = []string{}
		}

		// Compute per-resource utilization
		resUsages := flavorQuotas[name]
		resData := make([]map[string]any, 0)
		maxUtilization := float64(0)
		hasUsage := false

		if resUsages != nil {
			for resName, usage := range resUsages {
				utilPct := float64(0)
				if usage.nominalQuota > 0 {
					utilPct = math.Round(usage.used / usage.nominalQuota * 100)
				}
				if utilPct > maxUtilization {
					maxUtilization = utilPct
				}
				if usage.used > 0 {
					hasUsage = true
				}
				resData = append(resData, map[string]any{
					"resource":        resName,
					"nominal_quota":   usage.nominalQuota,
					"total_used":      usage.used,
					"utilization_pct": utilPct,
				})
			}
		}

		if maxUtilization > 80 {
			over80++
		}
		if !hasUsage && len(queuesUsing) > 0 {
			unused++
		}

		flavorData := map[string]any{
			"name":           name,
			"node_labels":    labelMap,
			"queues_using":   queuesUsing,
			"resource_usage": resData,
		}
		flavorList = append(flavorList, flavorData)
	}

	data["flavors"] = flavorList
	data["summary"] = map[string]any{
		"total_flavors":           len(flavors),
		"over_80_pct_utilization": over80,
		"unused_flavors":          unused,
	}

	return data, nil
}

func appendUnique(slice []string, item string) []string {
	for _, s := range slice {
		if s == item {
			return slice
		}
	}
	return append(slice, item)
}

// parseResourceQuantity parses a Kubernetes resource quantity string into a float64.
// Handles simple cases like "100", "100m", "4Gi", "2000Mi".
func parseResourceQuantity(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}

	// Try parsing as a plain number first
	if val, err := strconv.ParseFloat(s, 64); err == nil {
		return val
	}

	// Handle common suffixes
	suffixes := map[string]float64{
		"m":  0.001,
		"Ki": 1024,
		"Mi": 1024 * 1024,
		"Gi": 1024 * 1024 * 1024,
		"Ti": 1024 * 1024 * 1024 * 1024,
		"K":  1000,
		"M":  1000000,
		"G":  1000000000,
		"T":  1000000000000,
	}

	for suffix, multiplier := range suffixes {
		if strings.HasSuffix(s, suffix) {
			numStr := strings.TrimSuffix(s, suffix)
			if val, err := strconv.ParseFloat(numStr, 64); err == nil {
				return val * multiplier
			}
		}
	}

	return 0
}
