package business

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/kiali/kiali/models"
	"github.com/kiali/kiali/prometheus"
)

func agentgatewayGatewayResource(namespace, workload string) string {
	if namespace == "" || workload == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s", namespace, workload)
}

func (in *MetricsService) prometheusHasAgentgatewayGateway(ctx context.Context, gatewayResource string) bool {
	if gatewayResource == "" {
		return false
	}
	selector := fmt.Sprintf(`{gateway="%s"}`, gatewayResource)
	names, err := in.prom.GetMetricsForLabels(ctx, []string{"agentgateway_requests_total"}, selector)
	if err != nil {
		return false
	}
	return len(names) > 0
}

func (in *MetricsService) shouldUseAgentgatewayMetrics(ctx context.Context, q *models.IstioMetricsQuery) bool {
	if q.Workload == "" || q.Namespace == "" {
		return false
	}
	if q.Service != "" || q.App != "" {
		return false
	}
	gatewayResource := agentgatewayGatewayResource(q.Namespace, q.Workload)
	return in.prometheusHasAgentgatewayGateway(ctx, gatewayResource)
}

func (in *MetricsService) fetchAllAgentgatewayMetrics(ctx context.Context, q models.IstioMetricsQuery, scaler func(n string) float64) (models.MetricsMap, error) {
	gatewayResource := agentgatewayGatewayResource(q.Namespace, q.Workload)
	lb := NewAgentgatewayMetricsLabelsBuilder(gatewayResource)
	labels := lb.Build()
	labelsError := lb.BuildForErrors()
	grouping := strings.Join(q.ByLabels, ",")

	var wg sync.WaitGroup
	fetchRate := func(p8sFamilyName string, metric *prometheus.Metric, lbl []string) {
		defer wg.Done()
		m := in.prom.FetchRateRange(ctx, p8sFamilyName, lbl, grouping, &q.RangeQuery)
		*metric = m
	}

	fetchHisto := func(p8sFamilyName string, histo *prometheus.Histogram) {
		defer wg.Done()
		h := in.prom.FetchHistogramRange(ctx, p8sFamilyName, labels, grouping, &q.RangeQuery)
		*histo = h
	}

	type resultHolder struct {
		metric     prometheus.Metric
		histo      prometheus.Histogram
		definition agentgatewayMetric
	}
	maxResults := len(agentgatewayMetrics)
	if len(q.Filters) != 0 {
		maxResults = len(q.Filters)
	}
	results := make([]*resultHolder, 0, maxResults)

	for _, agMetric := range agentgatewayMetrics {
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

	metrics := make(models.MetricsMap)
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
		metrics[result.definition.kialiName] = append(metrics[result.definition.kialiName], converted...)
	}
	return metrics, nil
}

// AgentgatewayGatewayHasTraffic reports whether Prometheus has scraped agentgateway HTTP metrics for a gateway resource.
func (in *MetricsService) AgentgatewayGatewayHasTraffic(ctx context.Context, namespace, gatewayName string, queryTime time.Time) bool {
	return in.prometheusHasAgentgatewayGateway(ctx, agentgatewayGatewayResource(namespace, gatewayName))
}
