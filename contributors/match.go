package contributors

import (
	"context"
	"strings"

	"github.com/kiali/kiali/config"
	"github.com/kiali/kiali/prometheus"
)

// Match returns true when the contributor match config is satisfied by namespace-scoped signals.
func Match(cfg config.GraphTelemetryContributorMatch, gatewayClasses []string, namespaceHasAgentgatewayMetrics bool) bool {
	if cfg.DetectViaMetrics && namespaceHasAgentgatewayMetrics {
		return true
	}
	if len(cfg.GatewayClassNames) == 0 {
		return false
	}
	classSet := make(map[string]struct{}, len(gatewayClasses))
	for _, c := range gatewayClasses {
		classSet[strings.ToLower(c)] = struct{}{}
	}
	for _, want := range cfg.GatewayClassNames {
		if _, ok := classSet[strings.ToLower(want)]; ok {
			return true
		}
	}
	return false
}

// NamespaceHasAgentgatewayMetrics reports whether Prometheus has agentgateway HTTP metrics for any gateway in namespace.
func NamespaceHasAgentgatewayMetrics(ctx context.Context, prom prometheus.ClientInterface, namespace string) bool {
	if prom == nil || namespace == "" {
		return false
	}
	selector := `{gateway=~"` + namespace + `/.*"}`
	names, err := prom.GetMetricsForLabels(ctx, []string{AgentgatewayRequestsMetric}, selector)
	return err == nil && len(names) > 0
}

// GatewayHasAgentgatewayMetrics reports whether Prometheus has agentgateway HTTP metrics for gateway resource namespace/name.
func GatewayHasAgentgatewayMetrics(ctx context.Context, prom prometheus.ClientInterface, namespace, gatewayName string) bool {
	if prom == nil || namespace == "" || gatewayName == "" {
		return false
	}
	selector := `{gateway="` + namespace + `/` + gatewayName + `"}`
	names, err := prom.GetMetricsForLabels(ctx, []string{AgentgatewayRequestsMetric}, selector)
	return err == nil && len(names) > 0
}

// GatewayResourceKey returns the agentgateway Prometheus gateway label value.
func GatewayResourceKey(namespace, gatewayName string) string {
	if namespace == "" || gatewayName == "" {
		return ""
	}
	return namespace + "/" + gatewayName
}
