package agentgateway

import (
	"context"
	"strings"
	"sync"

	"github.com/kiali/kiali/config"
	telcontrib "github.com/kiali/kiali/contributors"
	"github.com/kiali/kiali/models"
	"github.com/kiali/kiali/prometheus"
)

// Contributor implements workload metrics for Istio agentgateway gateways.
type Contributor struct{}

func (Contributor) Name() string {
	return telcontrib.NameAgentgateway
}

func (Contributor) Applies(ctx context.Context, _ config.GraphTelemetryContributorConfig, q *models.IstioMetricsQuery, client prometheus.ClientInterface) bool {
	if q.Workload == "" || q.Namespace == "" {
		return false
	}
	if q.Service != "" || q.App != "" {
		return false
	}
	return telcontrib.GatewayHasAgentgatewayMetrics(ctx, client, q.Namespace, q.Workload)
}

func (Contributor) Fetch(ctx context.Context, q models.IstioMetricsQuery, client prometheus.ClientInterface, scaler func(n string) float64) (models.MetricsMap, error) {
	gatewayResource := telcontrib.GatewayResourceKey(q.Namespace, q.Workload)
	lb := NewLabelsBuilder(gatewayResource)
	labels := lb.Build()
	labelsError := lb.BuildForErrors()
	grouping := strings.Join(q.ByLabels, ",")

	var wg sync.WaitGroup
	fetchRate := func(p8sFamilyName string, metric *prometheus.Metric, lbl []string) {
		defer wg.Done()
		m := client.FetchRateRange(ctx, p8sFamilyName, lbl, grouping, &q.RangeQuery)
		*metric = m
	}

	fetchHisto := func(p8sFamilyName string, histo *prometheus.Histogram) {
		defer wg.Done()
		h := client.FetchHistogramRange(ctx, p8sFamilyName, labels, grouping, &q.RangeQuery)
		*histo = h
	}

	type resultHolder struct {
		metric     prometheus.Metric
		histo      prometheus.Histogram
		definition metricDefinition
	}
	maxResults := len(metrics)
	if len(q.Filters) != 0 {
		maxResults = len(q.Filters)
	}
	results := make([]*resultHolder, 0, maxResults)

	for _, agMetric := range metrics {
		doFetch := len(q.Filters) == 0
		if !doFetch {
			for _, filter := range q.Filters {
				if filter == agMetric.kialiName {
					doFetch = true
					break
				}
			}
		}
		if !doFetch {
			continue
		}
		wg.Add(1)
		result := resultHolder{definition: agMetric}
		results = append(results, &result)
		if agMetric.isHisto {
			go fetchHisto(agMetric.promName, &result.histo)
		} else {
			labelsToUse := agMetric.labelsToUse(labels, labelsError)
			go fetchRate(agMetric.promName, &result.metric, labelsToUse)
		}
	}
	wg.Wait()

	out := make(models.MetricsMap)
	for _, result := range results {
		if result == nil {
			continue
		}
		conversionParams := models.ConversionParams{Scale: 1.0}
		if result.definition.kialiName == "request_duration_millis" {
			conversionParams.Scale = 1000.0
		}
		if scaler != nil {
			scale := scaler(result.definition.kialiName)
			if scale != 0.0 {
				conversionParams.Scale *= scale
			}
		}
		var converted []models.Metric
		var err error
		if result.definition.isHisto {
			converted, err = models.ConvertHistogram(result.definition.kialiName, result.histo, conversionParams)
		} else {
			converted, err = models.ConvertMetric(result.definition.kialiName, result.metric, conversionParams)
		}
		if err != nil {
			return nil, err
		}
		out[result.definition.kialiName] = append(out[result.definition.kialiName], converted...)
	}
	return out, nil
}
