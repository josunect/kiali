package istio

import (
	"context"
	"strings"

	"github.com/kiali/kiali/business"
	"github.com/kiali/kiali/config"
	"github.com/kiali/kiali/graph"
	"github.com/kiali/kiali/graph/telemetry/istio/appender"
	"github.com/kiali/kiali/log"
)

const ContributorAgentgateway = "agentgateway"

// telemetryContributorContext carries per-namespace state for telemetry contributors.
type telemetryContributorContext struct {
	cluster       string
	ctx           context.Context
	globalInfo    *appender.GlobalInfo
	namespace     string
	namespaceInfo graph.NamespaceInfo
	o             graph.TelemetryOptions
	trafficMap    graph.TrafficMap
}

type telemetryContributor interface {
	name() string
	applies(c *telemetryContributorContext, cfg config.GraphTelemetryContributorConfig) bool
	contribute(c *telemetryContributorContext) error
}

func runTelemetryContributors(ctx context.Context, namespace string, namespaceInfo graph.NamespaceInfo, trafficMap graph.TrafficMap, o graph.TelemetryOptions, globalInfo *appender.GlobalInfo) {
	contributors := globalInfo.Conf.EffectiveGraphTelemetryContributors()
	if len(contributors) == 0 {
		return
	}

	cluster := config.GetSafeClusterName(globalInfo.Conf.KubernetesConfig.ClusterName)
	tctx := &telemetryContributorContext{
		ctx:           ctx,
		namespace:     namespace,
		namespaceInfo: namespaceInfo,
		trafficMap:    trafficMap,
		o:             o,
		globalInfo:    globalInfo,
		cluster:       cluster,
	}

	registry := defaultTelemetryContributors()
	for _, cfg := range contributors {
		if cfg.Name == "" || !cfg.Enabled {
			continue
		}
		impl, ok := registry[cfg.Name]
		if !ok {
			log.FromContext(ctx).Warn().Msgf("Unknown graph telemetry contributor [%s]", cfg.Name)
			continue
		}
		if !impl.applies(tctx, cfg) {
			continue
		}
		if err := impl.contribute(tctx); err != nil {
			log.FromContext(ctx).Warn().Err(err).Msgf("Graph telemetry contributor [%s] failed for namespace [%s]", cfg.Name, namespace)
		}
	}
}

func namespaceGatewayClassNames(ctx context.Context, gi *appender.GlobalInfo, cluster, namespace string) []string {
	if gi == nil || gi.Business == nil {
		return nil
	}
	criteria := business.IstioConfigCriteria{IncludeK8sGateways: true}
	list, err := gi.Business.IstioConfig.GetIstioConfigListForNamespace(ctx, cluster, namespace, criteria)
	if err != nil {
		log.FromContext(ctx).Debug().Err(err).Msgf("Could not list Gateway API gateways in namespace [%s]", namespace)
		return nil
	}
	classes := make([]string, 0, len(list.K8sGateways))
	for _, gw := range list.K8sGateways {
		if gw == nil || gw.Spec.GatewayClassName == "" {
			continue
		}
		classes = append(classes, string(gw.Spec.GatewayClassName))
	}
	return classes
}

func contributorMatch(cfg config.GraphTelemetryContributorMatch, classes []string, hasAgentgatewayMetrics bool) bool {
	if cfg.DetectViaMetrics && hasAgentgatewayMetrics {
		return true
	}
	if len(cfg.GatewayClassNames) == 0 {
		return false
	}
	classSet := make(map[string]struct{}, len(classes))
	for _, c := range classes {
		classSet[strings.ToLower(c)] = struct{}{}
	}
	for _, want := range cfg.GatewayClassNames {
		if _, ok := classSet[strings.ToLower(want)]; ok {
			return true
		}
	}
	return false
}

func namespaceHasAgentgatewayMetrics(ctx context.Context, gi *appender.GlobalInfo, namespace string) bool {
	if gi == nil || gi.PromClient == nil || namespace == "" {
		return false
	}
	selector := `{gateway=~"` + namespace + `/.*"}`
	names, err := gi.PromClient.GetMetricsForLabels(ctx, []string{agentgatewayRequestsMetric}, selector)
	return err == nil && len(names) > 0
}
