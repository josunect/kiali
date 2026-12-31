package contributors

import (
	"context"

	"github.com/kiali/kiali/business/metrics/contributors/agentgateway"
	"github.com/kiali/kiali/config"
	telcontrib "github.com/kiali/kiali/contributors"
	"github.com/kiali/kiali/models"
	prom "github.com/kiali/kiali/prometheus"
)

// WorkloadMetricsContributor fetches workload-scoped metrics from a non-default Prometheus metric family.
type WorkloadMetricsContributor interface {
	Name() string
	Applies(ctx context.Context, cfg config.GraphTelemetryContributorConfig, q *models.IstioMetricsQuery, client prom.ClientInterface) bool
	Fetch(ctx context.Context, q models.IstioMetricsQuery, client prom.ClientInterface, scaler func(n string) float64) (models.MetricsMap, error)
}

func defaultWorkloadMetricsContributors() map[string]WorkloadMetricsContributor {
	return map[string]WorkloadMetricsContributor{
		telcontrib.NameAgentgateway: agentgateway.Contributor{},
	}
}

// FetchWorkloadMetrics returns metrics from the first matching contributor, or nil when none apply.
func FetchWorkloadMetrics(ctx context.Context, conf *config.Config, q models.IstioMetricsQuery, client prom.ClientInterface, scaler func(n string) float64) (models.MetricsMap, bool, error) {
	registry := defaultWorkloadMetricsContributors()
	for _, cfg := range conf.EffectiveGraphTelemetryContributors() {
		if cfg.Name == "" || !cfg.MetricsEnabled() {
			continue
		}
		impl, ok := registry[cfg.Name]
		if !ok {
			continue
		}
		if !impl.Applies(ctx, cfg, &q, client) {
			continue
		}
		metrics, err := impl.Fetch(ctx, q, client, scaler)
		return metrics, true, err
	}
	return nil, false, nil
}
