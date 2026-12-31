package contributors

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kiali/kiali/config"
	telcontrib "github.com/kiali/kiali/contributors"
	"github.com/kiali/kiali/models"
	"github.com/kiali/kiali/prometheus"
)

func TestFetchWorkloadMetricsDisabledByConfig(t *testing.T) {
	conf := config.NewConfig()
	metricsOff := false
	conf.KialiFeatureFlags.GraphTelemetry.Contributors = []config.GraphTelemetryContributorConfig{
		{
			Enabled: true,
			Graph:   ptrBool(true),
			Match:   config.GraphTelemetryContributorMatch{DetectViaMetrics: true},
			Metrics: &metricsOff,
			Name:    telcontrib.NameAgentgateway,
		},
	}
	config.Set(conf)

	client, err := prometheus.NewClient(*conf, "")
	require.NoError(t, err)

	q := models.IstioMetricsQuery{Namespace: "bookinfo", Workload: "bookinfo-gateway"}
	q.FillDefaults()

	_, ok, err := FetchWorkloadMetrics(context.Background(), conf, q, client, nil)
	require.NoError(t, err)
	assert.False(t, ok)
}

func ptrBool(b bool) *bool {
	return &b
}
