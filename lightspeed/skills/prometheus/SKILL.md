---
name: prometheus
description: Query Prometheus metrics for Kueue operational data. Use when analyzing workload admission trends, queue utilization over time, controller performance, or when the readiness data suggests an issue that needs historical context.
allowed-tools: Bash(curl:*)
---

# Prometheus Metrics for Kueue

Query Prometheus for Kueue-specific metrics to validate trends and provide
historical context for readiness findings.

## Access

Prometheus is available via the OpenShift monitoring stack:

```bash
# Get the Prometheus route
PROM_URL=$(oc get route -n openshift-monitoring prometheus-k8s -o jsonpath='{.spec.host}')
TOKEN=$(oc whoami -t)

# Query a metric
curl -sk -H "Authorization: Bearer $TOKEN" \
  "https://$PROM_URL/api/v1/query?query=kueue_pending_workloads"
```

## Key Kueue Metrics

### Workload Metrics

| Metric | Description |
|---|---|
| `kueue_pending_workloads` | Number of pending workloads per ClusterQueue |
| `kueue_admitted_active_workloads` | Number of admitted active workloads per ClusterQueue |
| `kueue_evicted_workloads_total` | Total evicted workloads (counter) |
| `kueue_admission_attempts_total` | Total admission attempts by result (success/failure) |
| `kueue_admission_wait_time_seconds` | Time workloads spend waiting for admission |

### Queue Metrics

| Metric | Description |
|---|---|
| `kueue_cluster_queue_resource_usage` | Current resource usage per ClusterQueue and flavor |
| `kueue_cluster_queue_nominal_quota` | Configured nominal quota per ClusterQueue and flavor |
| `kueue_cluster_queue_borrowing_limit` | Configured borrowing limit |
| `kueue_cluster_queue_lending_limit` | Configured lending limit |
| `kueue_cluster_queue_status` | ClusterQueue status (active/stopped) |

### Controller Metrics

| Metric | Description |
|---|---|
| `kueue_admission_cycle_preemption_skips` | Preemption skips per cycle |
| `controller_runtime_reconcile_total` | Total reconciliation attempts |
| `controller_runtime_reconcile_errors_total` | Reconciliation errors |
| `controller_runtime_reconcile_time_seconds` | Reconciliation latency |

## Common Queries

### Pending workloads trend (last 1 hour)
```bash
curl -sk -H "Authorization: Bearer $TOKEN" \
  "https://$PROM_URL/api/v1/query_range?query=sum(kueue_pending_workloads)&start=$(date -d '1 hour ago' +%s)&end=$(date +%s)&step=60"
```

### Resource utilization per ClusterQueue
```bash
curl -sk -H "Authorization: Bearer $TOKEN" \
  "https://$PROM_URL/api/v1/query?query=kueue_cluster_queue_resource_usage/kueue_cluster_queue_nominal_quota"
```

### Eviction rate (last 24 hours)
```bash
curl -sk -H "Authorization: Bearer $TOKEN" \
  "https://$PROM_URL/api/v1/query?query=increase(kueue_evicted_workloads_total[24h])"
```

### Admission wait time P99
```bash
curl -sk -H "Authorization: Bearer $TOKEN" \
  "https://$PROM_URL/api/v1/query?query=histogram_quantile(0.99,rate(kueue_admission_wait_time_seconds_bucket[1h]))"
```

### Controller restart count
```bash
curl -sk -H "Authorization: Bearer $TOKEN" \
  "https://$PROM_URL/api/v1/query?query=kube_pod_container_status_restarts_total{namespace='openshift-kueue-operator',container='manager'}"
```
