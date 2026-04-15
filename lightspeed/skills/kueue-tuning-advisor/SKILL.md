---
name: kueue-tuning-advisor
description: Analyze Kueue operational state and recommend configuration tuning. Use when evaluating queue sizing, resource flavor allocation, cohort balance, preemption policy, or workload wait times. Also use when asked about optimizing Kueue performance or capacity planning.
---

# Kueue Tuning Advisor

## 1. Purpose

Analyze the operational state of a Kueue deployment and produce actionable
tuning recommendations for queues, flavors, cohorts, and workload management.

The proposal request includes pre-collected operational data (JSON) gathered
by the Kueue operator. Analyze this data, identify optimization opportunities,
and produce specific configuration recommendations. Do not re-collect cluster
data — it is already in the request.

## 2. Inputs

The proposal request contains:
- Current Kueue operand version
- **Kueue operational data JSON** — pre-collected by the Kueue operator with results from 8 parallel checks

The operational JSON is embedded in the request between ` ```json ` markers under
the "Kueue Operational Data" heading. Parse it to begin analysis.

**Operational JSON structure:**

```json
{
  "current_version": "1.4.0",
  "target_version": "",
  "checks": {
    "controller_health":          { "_status": "ok", "summary": {...}, ... },
    "webhook_health":             { "_status": "ok", "summary": {...}, ... },
    "jobset_lws_health":          { "_status": "ok", "summary": {...}, ... },
    "cluster_queue_status":       { "_status": "ok", "summary": {...}, ... },
    "workload_status":            { "_status": "ok", "summary": {...}, ... },
    "resource_flavor_utilization": { "_status": "ok", "summary": {...}, ... },
    "admission_check_status":     { "_status": "ok", "summary": {...}, ... },
    "cohort_balance":             { "_status": "ok", "summary": {...}, ... }
  },
  "meta": {
    "total_checks": 8,
    "checks_ok": 8,
    "checks_errored": 0,
    "elapsed_seconds": 0.45
  }
}
```

### What the checks cover

| Check key | What it assesses |
|---|---|
| `controller_health` | Kueue controller manager health and stability |
| `webhook_health` | Webhook infrastructure health |
| `jobset_lws_health` | Co-managed operator health |
| `cluster_queue_status` | Per-queue: status, pending/admitted counts, flavor usage, cohort membership |
| `workload_status` | Pending/admitted/evicted counts, wait time distribution, long-pending workloads |
| `resource_flavor_utilization` | Per-flavor: quota vs actual usage, utilization percentage |
| `admission_check_status` | AdmissionCheck health |
| `cohort_balance` | Per-cohort: member queues, borrowing/lending activity, quota distribution |

## 3. Analysis Areas

### 3.1 Queue Sizing

Look at `cluster_queue_status` and `workload_status`:

- **Over-provisioned queues**: ClusterQueues with high nominal quotas but low utilization
  (<20%). Recommendation: reduce nominal quota, freeing resources for other queues.

- **Under-provisioned queues**: ClusterQueues with consistently high pending workloads
  (>10 pending for >5 min). Recommendation: increase nominal quota or add borrowing
  from a cohort.

- **Stopped queues**: ClusterQueues with `stopPolicy` set. If they have pending workloads,
  flag for administrator attention.

### 3.2 ResourceFlavor Allocation

Look at `resource_flavor_utilization` and `cluster_queue_status`:

- **Exhausted flavors**: Flavors with >90% utilization across all queues. Recommendation:
  add capacity or configure alternative flavors as fallbacks.

- **Idle flavors**: Flavors with <10% utilization. Recommendation: consider removing or
  repurposing if no workloads target them.

- **Missing fallbacks**: Queues configured with a single flavor that is near capacity.
  Recommendation: add a second flavor (e.g., different instance type) as a fallback.

### 3.3 Cohort Balance

Look at `cohort_balance`:

- **Imbalanced cohorts**: One queue consistently borrowing from others in the cohort.
  Recommendation: adjust nominal quotas to match actual demand patterns.

- **Missing cohorts**: Queues with related workloads not grouped into cohorts.
  Recommendation: create a cohort to enable resource sharing.

- **Lending limit issues**: Overly restrictive lending limits preventing effective sharing.
  Recommendation: increase lending limits or remove them if full sharing is acceptable.

- **No borrowing limits**: Queues that can borrow unlimited resources, potentially
  starving other cohort members. Recommendation: set borrowing limits.

### 3.4 Preemption Policy

Look at `workload_status` (eviction data) and `cluster_queue_status`:

- **High eviction rate**: Many evicted workloads suggest preemption thrashing.
  Recommendation: switch from Classical to FairSharing preemption, or adjust
  priority classes.

- **No preemption**: All workloads wait indefinitely, leading to long queue times.
  Recommendation: enable preemption for lower-priority workloads.

### 3.5 Workload Wait Times

Look at `workload_status`:

- **Long-pending workloads**: Workloads waiting >30 minutes. Identify which queue
  they belong to and cross-reference with queue quota and flavor utilization.

- **Wait time distribution skew**: If most workloads start quickly but some wait
  very long, investigate priority class distribution.

### 3.6 AdmissionCheck Health

Look at `admission_check_status`:

- **Inactive checks**: Checks that are not active may be blocking workload admission.
  Recommendation: investigate and fix or remove stale checks.

## 4. Recommendation Output

For each recommendation, provide:

- **area**: Which configuration area (quota, flavor, cohort, preemption, admission_check, workload_management)
- **severity**: high (workloads severely impacted), medium (suboptimal but functional), low (minor optimization)
- **title**: Short actionable title
- **detail**: Full explanation with data from the readiness checks
- **current_config**: Current relevant configuration
- **recommended_config**: Specific change, preferably as YAML snippet or oc command
- **expected_impact**: Quantified improvement estimate

### Example Recommendation

```
area: quota
severity: high
title: Increase GPU quota for team-ml ClusterQueue
detail: >
  ClusterQueue "team-ml-cq" has 47 pending workloads with an average wait time
  of 45 minutes. The queue's ResourceFlavor "gpu-a100" is at 95% utilization
  (38/40 GPUs). The "team-data-cq" in the same cohort has only 12% GPU
  utilization (5/40 GPUs).
current_config: |
  # team-ml-cq nominal quota
  cpu: 100, memory: 200Gi, nvidia.com/gpu: 40
recommended_config: |
  # Option A: Increase nominal quota
  cpu: 100, memory: 200Gi, nvidia.com/gpu: 60
  # Option B: Increase borrowing limit in cohort
  borrowingLimit: nvidia.com/gpu: 20
expected_impact: >
  Reduce average wait time for team-ml GPU workloads from 45m to under 10m.
```

## 5. Failure Modes — What NOT to Do

1. **Never recommend changes without data backing.** Every recommendation must
   reference specific check results.

2. **Never recommend removing quotas entirely.** Quotas exist for multi-tenancy;
   suggest adjustments, not removal.

3. **Never recommend cohort changes without considering all member queues.** A
   change that helps one queue may starve another.

4. **Never assume workload patterns are static.** Recommend monitoring and
   iterating rather than one-time large changes.

## 6. Using Other Skills

- **`prometheus`** — Query historical metrics to validate trends (e.g., is the
  high pending count a spike or persistent pattern?). Key metrics:
  `kueue_pending_workloads`, `kueue_admitted_active_workloads`,
  `kueue_cluster_queue_resource_usage`.

- **`platform-docs`** — Reference Kueue configuration documentation for correct
  syntax and available options.
