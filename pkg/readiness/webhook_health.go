package readiness

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"math"
	"time"

	"k8s.io/client-go/dynamic"
	"k8s.io/klog/v2"
)

// WebhookHealthCheck assesses webhook service availability and certificate expiry.
type WebhookHealthCheck struct{}

func (ch *WebhookHealthCheck) Name() string { return "webhook_health" }

func (ch *WebhookHealthCheck) Run(ctx context.Context, c dynamic.Interface, current, target string) (map[string]any, error) {
	data := map[string]any{}
	var errors []map[string]any

	// Check webhook service
	svc, err := GetNamespacedResource(ctx, c, GVRService, KueueOperatorNamespace, "kueue-webhook-service")
	if err != nil {
		data["service"] = map[string]any{"name": "kueue-webhook-service", "exists": false}
		SectionError(&errors, "service", err)
	} else {
		clusterIP := NestedString(svc.Object, "spec", "clusterIP")
		data["service"] = map[string]any{
			"name":       "kueue-webhook-service",
			"exists":     true,
			"cluster_ip": clusterIP,
		}
	}

	// Check certificate expiry from webhook secret
	certValid := false
	expiryDays := float64(-1)
	expiryWarning := false

	secret, err := GetNamespacedResource(ctx, c, GVRSecret, KueueOperatorNamespace, "kueue-webhook-server-cert")
	if err != nil {
		data["cert"] = map[string]any{"secret_exists": false}
		SectionError(&errors, "cert", err)
	} else {
		certData := map[string]any{"secret_exists": true}

		// Try to parse the TLS certificate
		tlsCrt, found, _ := unstructuredNestedStringFromData(secret.Object)
		if found && tlsCrt != "" {
			block, _ := pem.Decode([]byte(tlsCrt))
			if block != nil {
				cert, parseErr := x509.ParseCertificate(block.Bytes)
				if parseErr != nil {
					klog.V(4).Infof("Failed to parse webhook cert: %v", parseErr)
				} else {
					expiryDays = math.Floor(time.Until(cert.NotAfter).Hours() / 24)
					certValid = expiryDays > 0
					expiryWarning = expiryDays < 30
					certData["expiry_days_remaining"] = expiryDays
					certData["not_after"] = cert.NotAfter.Format(time.RFC3339)
				}
			}
		}
		data["cert"] = certData
	}

	// Check mutating webhook configuration
	mwc, err := GetResource(ctx, c, GVRMutatingWebhook, "kueue-mutating-webhook-configuration")
	if err != nil {
		SectionError(&errors, "mutating_webhooks", err)
	} else {
		webhooks := NestedSlice(mwc.Object, "webhooks")
		data["mutating_webhooks"] = map[string]any{
			"name":        mwc.GetName(),
			"rules_count": len(webhooks),
		}
	}

	// Check validating webhook configuration
	vwc, err := GetResource(ctx, c, GVRValidatingWebhook, "kueue-validating-webhook-configuration")
	if err != nil {
		SectionError(&errors, "validating_webhooks", err)
	} else {
		webhooks := NestedSlice(vwc.Object, "webhooks")
		data["validating_webhooks"] = map[string]any{
			"name":        vwc.GetName(),
			"rules_count": len(webhooks),
		}
	}

	serviceExists := false
	if svcData, ok := data["service"].(map[string]any); ok {
		serviceExists, _ = svcData["exists"].(bool)
	}

	data["summary"] = map[string]any{
		"service_exists":     serviceExists,
		"cert_valid":         certValid,
		"cert_expiry_warning": expiryWarning,
	}

	if len(errors) > 0 {
		data["errors"] = errors
	}

	return data, nil
}

// unstructuredNestedStringFromData extracts the tls.crt field from a Secret's data.
func unstructuredNestedStringFromData(obj map[string]interface{}) (string, bool, error) {
	data, exists, err := unstructuredNestedMapFromStringInterface(obj, "data")
	if err != nil || !exists {
		return "", false, err
	}
	val, ok := data["tls.crt"].(string)
	return val, ok, nil
}

func unstructuredNestedMapFromStringInterface(obj map[string]interface{}, fields ...string) (map[string]interface{}, bool, error) {
	val, found, err := nestedFieldNoCopy(obj, fields...)
	if !found || err != nil {
		return nil, found, err
	}
	m, ok := val.(map[string]interface{})
	if !ok {
		return nil, false, nil
	}
	return m, true, nil
}

func nestedFieldNoCopy(obj map[string]interface{}, fields ...string) (interface{}, bool, error) {
	var val interface{} = obj
	for _, field := range fields {
		m, ok := val.(map[string]interface{})
		if !ok {
			return nil, false, nil
		}
		val, ok = m[field]
		if !ok {
			return nil, false, nil
		}
	}
	return val, true, nil
}
