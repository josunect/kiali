package business

import (
	"context"
	"testing"

	"github.com/prometheus/common/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kiali/kiali/config"
	"github.com/kiali/kiali/models"
	"github.com/kiali/kiali/prometheus"
	"github.com/kiali/kiali/prometheus/prometheustest"
)

func TestShouldUseAgentgatewayMetrics(t *testing.T) {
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
			Metric: model.Metric{model.MetricNameLabel: "agentgateway_requests_total"},
			Value:  1,
		},
	})

	assert.True(t, srv.shouldUseAgentgatewayMetrics(context.Background(), &q))
}

func TestAgentgatewayMetricsLabelsBuilderErrors(t *testing.T) {
	lb := NewAgentgatewayMetricsLabelsBuilder("bookinfo/bookinfo-gateway")
	assert.Equal(t, `{gateway="bookinfo/bookinfo-gateway"}`, lb.Build())
	errs := lb.BuildForErrors()
	require.Len(t, errs, 1)
	assert.Contains(t, errs[0], `status=~"4..|5.."`)
}
