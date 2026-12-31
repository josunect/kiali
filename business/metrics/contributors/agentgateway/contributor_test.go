package agentgateway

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

func TestContributorApplies(t *testing.T) {
	conf := config.NewConfig()
	cfg := config.GraphTelemetryContributorConfig{
		Enabled: true,
		Name:    telcontrib.NameAgentgateway,
	}
	api := new(prometheustest.PromAPIMock)
	client, err := prometheus.NewClient(*conf, "")
	require.NoError(t, err)
	client.Inject(api)

	q := models.IstioMetricsQuery{Namespace: "bookinfo", Workload: "bookinfo-gateway"}
	q.FillDefaults()

	api.OnQueryTime(`count({gateway="bookinfo/bookinfo-gateway"}) by (__name__)`, nil, model.Vector{
		&model.Sample{
			Metric: model.Metric{model.MetricNameLabel: telcontrib.AgentgatewayRequestsMetric},
			Value:  1,
		},
	})

	var c Contributor
	assert.True(t, c.Applies(context.Background(), cfg, &q, client))
}

func TestLabelsBuilderErrors(t *testing.T) {
	lb := NewLabelsBuilder("bookinfo/bookinfo-gateway")
	assert.Equal(t, `{gateway="bookinfo/bookinfo-gateway"}`, lb.Build())
	errs := lb.BuildForErrors()
	require.Len(t, errs, 1)
	assert.Contains(t, errs[0], `status=~"4..|5.."`)
}
