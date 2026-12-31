package business

import (
	"context"
	"testing"

	"github.com/prometheus/common/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kiali/kiali/config"
	telcontrib "github.com/kiali/kiali/contributors"
	"github.com/kiali/kiali/models"
	"github.com/kiali/kiali/prometheus"
	"github.com/kiali/kiali/prometheus/prometheustest"
)

func TestShouldUseAgentgatewayWorkloadMetrics(t *testing.T) {
	conf := config.NewConfig()
	config.Set(conf)
	api := new(prometheustest.PromAPIMock)
	client, err := prometheus.NewClient(*conf, "")
	require.NoError(t, err)
	client.Inject(api)

	srv := NewMetricsService(client, config.Get())
	q := models.IstioMetricsQuery{Namespace: "bookinfo", Workload: "bookinfo-gateway"}
	q.FillDefaults()

	api.OnQueryTime(`count({gateway="bookinfo/bookinfo-gateway"}) by (__name__)`, nil, model.Vector{
		&model.Sample{
			Metric: model.Metric{model.MetricNameLabel: telcontrib.AgentgatewayRequestsMetric},
			Value:  1,
		},
	})

	assert.True(t, srv.shouldUseAgentgatewayWorkloadMetrics(context.Background(), &q))
}