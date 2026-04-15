---
name: kueue-upgrade-advisor
description: Assess Kueue operand upgrade readiness and risk. Use when evaluating whether it is safe to upgrade the Kueue controller, when an operand upgrade is available, or when the user asks about upgrade risks, prerequisites, blockers, or best practices for Kueue.
---

# Kueue Upgrade Advisor

## 1. Purpose

Assess Kueue operand upgrade readiness and produce a structured risk report with
actionable prerequisites, blockers, and recommendations.

The proposal request includes pre-collected cluster readiness data (JSON)
gathered by the Kueue operator. Analyze this data, classify findings,
and produce a decision with evidence. Do not re-collect cluster data — it is
already in the request.

## 2. Inputs

The proposal request contains:
- Current and target Kueue operand version metadata
- **Cluster readiness JSON** — pre-collected by the Kueue operator with results from 8 parallel checks

The readiness JSON is embedded in the request between ` ```json ` markers under
the "Cluster Readiness Data" heading. Parse it to begin analysis.

**Readiness JSON structure:**

```json
{
  "current_version": "1.3.0",
  "target_version": "1.4.0",
  "checks": {
    "controller_health":          { "_status": "ok", "summary": {...}, ... },
    "webhook_health":             { "_status": "ok", "summary": {...}, ... },
    "jobset_lws_health":          { "_status": "ok", "summary": {...}, ... },
    "cluster_queue_status":       { "_status": "ok", "summary": {...}, ... },
    "workload_status":            { "_status": "ok", "summary": {...}, ... },
    "resource_flavor_utilization": { "_status": "ok", "summary": {...}, ... },
    "admission_check_status":     { "_status": "ok", "summary": {...}, ... },
    "inflight_workloads":         { "_status": "ok", "summary": {...}, ... }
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
| `controller_health` | Kueue controller manager deployment status, pod health, restart count |
| `webhook_health` | Webhook service availability, TLS certificate expiry, webhook configurations |
| `jobset_lws_health` | Co-managed JobSet and LWS operator health (when integrated) |
| `cluster_queue_status` | Per-ClusterQueue: active/stopped, pending/admitted workloads, flavor usage |
| `workload_status` | Workload backlog: pending/admitted/evicted counts, wait time distribution |
| `resource_flavor_utilization` | Per-ResourceFlavor usage vs nominal quota |
| `admission_check_status` | AdmissionCheck active/inactive status |
| `inflight_workloads` | Admitted workloads at risk of disruption during controller restart |

## 3. When to Investigate Further

After analyzing the readiness JSON, use other skills to dig deeper:

- **`prometheus`** — if `controller_health` shows high restarts, query
  `kueue_controller_restart_total` or pod restart metrics for trends
- **`platform-docs`** — for Kueue upgrade procedures, breaking changes
  between versions, or configuration migration guides

## 4. Decision Policy

### 4.1 Workflow

```
Step 1: Parse readiness data
  Extract the JSON from the proposal request. Review
  meta.checks_ok vs meta.total_checks for completeness.
                       |
Step 2: Verify data completeness
  Any check with _status "error" represents a gap in
  visibility. Note incomplete areas.
                       |
Step 3: Evaluate findings
  Walk through each check's summary and detail data:
  - Check controller health and restart counts
  - Verify webhook availability and cert validity
  - Assess inflight workload disruption risk
  - Review ClusterQueue states and pending workloads
  - Check co-managed operator health
                       |
Step 4: Classify and decide
  Assign each finding a severity per the table in 4.2.
  Then determine the overall assessment:
    recommend — all checks pass within acceptable thresholds
    caution   — findings exist but manageable with prerequisites
    block     — findings must be resolved before upgrade
    escalate  — insufficient data for confident assessment
                       |
                       v
               Produce structured risk report
```

### 4.2 Blocker Classification

| Check | Blocker if... | Warning if... |
|---|---|---|
| Controller health | Pod not running, > 5 restarts | > 0 restarts in last hour |
| Webhook health | Service missing, cert expired | Cert < 30 days remaining |
| JobSet/LWS health | Integrated operator unhealthy | N/A |
| ClusterQueue status | Stopped queues with pending workloads | High pending count (> 50) |
| Workload status | N/A | > 10 workloads pending > 30 min |
| ResourceFlavor util | N/A | Any flavor > 90% utilized |
| AdmissionCheck | Inactive admission checks | N/A |
| Inflight workloads | > 50 admitted workloads | > 20 admitted or any running > 1h |

### 4.3 Decision Matrix

| Blockers | Warnings | Decision |
|---|---|---|
| 0 | 0 | `recommend` |
| 0 | 1+ | `caution` |
| 1+ | any | `block` |
| Unable to assess | any | `escalate` |

## 5. Failure Modes — What NOT to Do

1. **Never recommend upgrading without analyzing the readiness data.** The JSON
   in the request is the source of truth.

2. **Never dismiss inflight workload risk.** Admitted workloads may lose quota
   reservations during controller restart.

3. **Never ignore stopped ClusterQueues with pending workloads.** These indicate
   intentional administrative holds that may conflict with an upgrade.

4. **Never assume webhook availability.** A missing webhook service means workloads
   cannot be submitted during the upgrade window.

5. **Never fabricate Kueue version compatibility information.** Use the
   `platform-docs` skill for version-specific details.

## 6. Using Other Skills

- **`platform-docs`** — Read official Kueue and OpenShift Kueue upgrade docs for
  version-specific procedures and breaking changes.

- **`prometheus`** — Query cluster metrics for trend analysis (controller restarts,
  workload admission rates, queue wait times).
