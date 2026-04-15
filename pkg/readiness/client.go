package readiness

import (
	"context"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
)

var (
	// Kueue resources
	GVRClusterQueue   = schema.GroupVersionResource{Group: "kueue.x-k8s.io", Version: "v1beta1", Resource: "clusterqueues"}
	GVRLocalQueue     = schema.GroupVersionResource{Group: "kueue.x-k8s.io", Version: "v1beta1", Resource: "localqueues"}
	GVRResourceFlavor = schema.GroupVersionResource{Group: "kueue.x-k8s.io", Version: "v1beta1", Resource: "resourceflavors"}
	GVRWorkload       = schema.GroupVersionResource{Group: "kueue.x-k8s.io", Version: "v1beta1", Resource: "workloads"}
	GVRAdmissionCheck = schema.GroupVersionResource{Group: "kueue.x-k8s.io", Version: "v1beta1", Resource: "admissionchecks"}

	// Kueue operator CRD
	GVRKueue = schema.GroupVersionResource{Group: "operator.openshift.io", Version: "v1", Resource: "kueues"}

	// Core resources
	GVRDeployment = schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	GVRPod        = schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	GVRService    = schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}
	GVRSecret     = schema.GroupVersionResource{Group: "", Version: "v1", Resource: "secrets"}

	// Webhook resources
	GVRValidatingWebhook = schema.GroupVersionResource{Group: "admissionregistration.k8s.io", Version: "v1", Resource: "validatingwebhookconfigurations"}
	GVRMutatingWebhook   = schema.GroupVersionResource{Group: "admissionregistration.k8s.io", Version: "v1", Resource: "mutatingwebhookconfigurations"}
)

const (
	// KueueOperatorNamespace is the namespace where the kueue operator runs.
	KueueOperatorNamespace = "openshift-kueue-operator"

	// KueueControllerManagerName is the name of the Kueue controller manager deployment.
	KueueControllerManagerName = "kueue-controller-manager"
)

// GetResource fetches a single cluster-scoped resource by name.
func GetResource(ctx context.Context, c dynamic.Interface, gvr schema.GroupVersionResource, name string) (*unstructured.Unstructured, error) {
	return c.Resource(gvr).Get(ctx, name, metav1.GetOptions{})
}

// GetNamespacedResource fetches a single namespaced resource.
func GetNamespacedResource(ctx context.Context, c dynamic.Interface, gvr schema.GroupVersionResource, namespace, name string) (*unstructured.Unstructured, error) {
	return c.Resource(gvr).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
}

// ListResources lists cluster-scoped resources, optionally filtered by label selector.
func ListResources(ctx context.Context, c dynamic.Interface, gvr schema.GroupVersionResource, labelSelector string) ([]unstructured.Unstructured, error) {
	opts := metav1.ListOptions{}
	if labelSelector != "" {
		opts.LabelSelector = labelSelector
	}
	list, err := c.Resource(gvr).List(ctx, opts)
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

// ListNamespacedResources lists resources in a specific namespace.
func ListNamespacedResources(ctx context.Context, c dynamic.Interface, gvr schema.GroupVersionResource, namespace, labelSelector string) ([]unstructured.Unstructured, error) {
	opts := metav1.ListOptions{}
	if labelSelector != "" {
		opts.LabelSelector = labelSelector
	}
	list, err := c.Resource(gvr).Namespace(namespace).List(ctx, opts)
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

// Condition represents a parsed Kubernetes status condition.
type Condition struct {
	Status         string `json:"status"`
	Reason         string `json:"reason"`
	Message        string `json:"message"`
	LastTransition string `json:"last_transition"`
}

// GetConditions extracts status.conditions from an unstructured object into a map keyed by type.
func GetConditions(obj *unstructured.Unstructured) map[string]Condition {
	conditions, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
	result := make(map[string]Condition, len(conditions))
	for _, raw := range conditions {
		c, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		t, _ := c["type"].(string)
		result[t] = Condition{
			Status:         strVal(c, "status"),
			Reason:         strVal(c, "reason"),
			Message:        strVal(c, "message"),
			LastTransition: strVal(c, "lastTransitionTime"),
		}
	}
	return result
}

// Convenience wrappers for nested field access.

func NestedString(obj map[string]interface{}, fields ...string) string {
	val, _, _ := unstructured.NestedString(obj, fields...)
	return val
}

func NestedInt64(obj map[string]interface{}, fields ...string) int64 {
	val, _, _ := unstructured.NestedInt64(obj, fields...)
	return val
}

func NestedBool(obj map[string]interface{}, fields ...string) bool {
	val, _, _ := unstructured.NestedBool(obj, fields...)
	return val
}

func NestedSlice(obj map[string]interface{}, fields ...string) []interface{} {
	val, _, _ := unstructured.NestedSlice(obj, fields...)
	return val
}

func NestedMap(obj map[string]interface{}, fields ...string) map[string]interface{} {
	val, _, _ := unstructured.NestedMap(obj, fields...)
	return val
}

func strVal(m map[string]interface{}, key string) string {
	v, _ := m[key].(string)
	return v
}

const (
	ConditionTrue  = "True"
	ConditionFalse = "False"
)

const (
	ConditionAvailable   = "Available"
	ConditionDegraded    = "Degraded"
	ConditionProgressing = "Progressing"
	ConditionActive      = "Active"
)

// FormatLabelSelector converts a map of labels to a label selector string.
func FormatLabelSelector(labels map[string]string) string {
	parts := make([]string, 0, len(labels))
	for k, v := range labels {
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, ",")
}
