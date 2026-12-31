package business

import (
	"context"
	"fmt"
	"strings"
	"sync"

	telcontrib "github.com/kiali/kiali/contributors"
	"github.com/kiali/kiali/models"
	"github.com/kiali/kiali/prometheus"
)

const agentgatewayStatusErrorRegex = "4..|5.."

type agentgatewayWorkloadMetric struct {
	kialiName      string
	promName       string
	isHisto        bool
	useErrorLabels bool
}

var agentgatewayWorkloadMetrics = []agentgatewayWorkloadMetric{
	{kialiName: "request_count", promName: "agentgateway_requests_total"},
	{kialiName: "request_error_count", promName: "agentgateway_requests_total", useErrorLabels: true},
	{kialiName: "request_duration_millis", promName: "agentgateway_request_duration_seconds", isHisto: true},
	{kialiName: "response_throughput", promName: "agentgateway_response_bytes_total"},
	{kialiName: "tcp_received", promName: "agentgateway_downstream_sent_bytes_total"},
	{kialiName: "tcp_sent", promName: "agentgateway_downstream_received_bytes_total"},
	{kialiName: "tcp_opened", promName: "agentgateway_downstream_connections_total"},
}

func agentgatewayWorkloadLabelMatchers(gatewayResource string) (labels string, labelsError []string) {
	if gatewayResource == "" {
		return "{}", nil
	}
	labels = fmt.Sprintf(`{gateway="%s"}`, gatewayResource)
	labelsError = []string{fmt.Sprintf(`{gateway="%s",status=~"%s"}`, gatewayResource, agentgatewayStatusErrorRegex)}
	return labels, labelsError
}

func (in *MetricsService) shouldUseAgentgatewayWorkloadMetrics(ctx context.Context, q *models.IstioMetricsQuery) bool {
	if q.Workload == "" || q.Namespace == "" || q.Service != "" || q.App != "" {
		return false
	}
	return telcontrib.GatewayHasAgentgatewayMetrics(ctx, in.prom, q.Namespace, q.Workload)
}

func (in *MetricsService) fetchAgentgatewayWorkloadMetrics(ctx context.Context, q models.IstioMetricsQuery, scaler func(n string) float64) (models.MetricsMap, error) {
	gatewayResource := telcontrib.GatewayResourceKey(q.Namespace, q.Workload)
	labels, labelsError := agentgatewayWorkloadLabelMatchers(gatewayResource)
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
		definition agentgatewayWorkloadMetric
	}
	results := make([]*resultHolder, 0, len(agentgatewayWorkloadMetrics))

	for _, def := range agentgatewayWorkloadMetrics {
		if len(q.Filters) > 0 {
			found := false
			for _, filter := range q.Filters {
				if filter == def.kialiName {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		wg.Add(1)
		result := resultHolder{definition: def}
		results = append(results, &result)
		if def.isHisto {
			go fetchHisto(def.promName, &result.histo)
		} else {
			lbl := []string{labels}
			if def.useErrorLabels {
				lbl = labelsError
			}
			go fetchRate(def.promName, &result.metric, lbl)
		}
	}
	wg.Wait()

	out := make(models.MetricsMap)
	for _, result := range results {
		conversionParams := models.ConversionParams{Scale: 1.0}
		if result.definition.kialiName == "request_duration_millis" {
			conversionParams.Scale = 1000.0
		}
		if scaler != nil {
			if scale := scaler(result.definition.kialiName); scale != 0.0 {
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
