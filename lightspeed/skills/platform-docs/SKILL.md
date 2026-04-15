---
name: platform-docs
description: Reference Kueue and OpenShift Kueue documentation for configuration guidance, upgrade procedures, and best practices. Use when the advisor needs to look up specific configuration syntax, version-specific breaking changes, or recommended patterns.
---

# Kueue Platform Documentation

Reference documentation for Kueue configuration and OpenShift integration.

## Key Resources

### Upstream Kueue Documentation
- **Main docs**: https://kueue.sigs.k8s.io/docs/
- **Concepts**: https://kueue.sigs.k8s.io/docs/concepts/
- **Configuration**: https://kueue.sigs.k8s.io/docs/reference/kueue-config.v1beta1/
- **API Reference**: https://kueue.sigs.k8s.io/docs/reference/kueue.v1beta1/
- **Changelog**: https://github.com/kubernetes-sigs/kueue/blob/main/CHANGELOG.md

### OpenShift Kueue Documentation
- **OpenShift Docs**: https://docs.openshift.com/ (search for "Kueue")
- **Operator Repository**: https://github.com/openshift/kueue-operator

## Key Concepts

### ClusterQueue
Cluster-scoped resource that defines resource quotas and admission policies.
- `spec.resourceGroups[]` — defines flavors and their quotas
- `spec.cohort` — groups queues for resource sharing
- `spec.preemption` — configures preemption behavior
- `spec.stopPolicy` — controls whether the queue accepts new workloads

### LocalQueue
Namespace-scoped resource that connects workloads to a ClusterQueue.
- `spec.clusterQueue` — references the backing ClusterQueue
- Workloads submit to LocalQueues, which route to ClusterQueues

### ResourceFlavor
Represents a set of nodes with specific characteristics (instance type, GPU model).
- `spec.nodeLabels` — node selector labels
- `spec.nodeTaints` — tolerations for nodes
- Referenced by ClusterQueue resourceGroups

### Cohort
Implicit grouping of ClusterQueues by `spec.cohort` name.
- Enables resource sharing (borrowing/lending) between member queues
- `borrowingLimit` — max resources a queue can borrow from the cohort
- `lendingLimit` — max resources a queue will lend to others

### AdmissionCheck
External checks that must pass before a workload is admitted.
- ProvisioningRequest — dynamic resource provisioning
- Custom controllers for specialized validation

### Preemption
- **Classical**: Priority-based, lower priority workloads evicted first
- **FairSharing**: Considers fair share of resources across queues

## Common Configuration Patterns

### Multi-tenant quota management
```yaml
apiVersion: kueue.x-k8s.io/v1beta1
kind: ClusterQueue
metadata:
  name: team-a-cq
spec:
  cohort: shared-pool
  resourceGroups:
  - coveredResources: ["cpu", "memory"]
    flavors:
    - name: default
      resources:
      - name: cpu
        nominalQuota: "100"
        borrowingLimit: "50"
        lendingLimit: "20"
      - name: memory
        nominalQuota: "200Gi"
```

### GPU workload scheduling
```yaml
apiVersion: kueue.x-k8s.io/v1beta1
kind: ClusterQueue
metadata:
  name: gpu-workloads
spec:
  resourceGroups:
  - coveredResources: ["nvidia.com/gpu"]
    flavors:
    - name: gpu-a100
      resources:
      - name: nvidia.com/gpu
        nominalQuota: "8"
    - name: gpu-v100  # fallback flavor
      resources:
      - name: nvidia.com/gpu
        nominalQuota: "16"
```

### Fair-sharing preemption
```yaml
apiVersion: kueue.x-k8s.io/v1beta1
kind: ClusterQueue
metadata:
  name: fair-sharing-cq
spec:
  preemption:
    reclaimWithinCohort: Any
    withinClusterQueue: LowerOrNewerEqualPriority
  fairSharing:
    weight: 1
```
