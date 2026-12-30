package business

const (
	agentgatewayStatusErrorRegex = "4..|5.."
)

type agentgatewayMetric struct {
	kialiName      string
	promName       string
	isHisto        bool
	useErrorLabels bool
}

// agentgatewayMetrics map Kiali metric names to agentgateway Prometheus series for gateway workloads.
var agentgatewayMetrics = []agentgatewayMetric{
	{
		kialiName: "request_count",
		promName:  "agentgateway_requests_total",
	},
	{
		kialiName:      "request_error_count",
		promName:       "agentgateway_requests_total",
		useErrorLabels: true,
	},
	{
		kialiName: "request_duration_millis",
		promName:  "agentgateway_request_duration_seconds",
		isHisto:   true,
	},
	{
		kialiName: "response_throughput",
		promName:  "agentgateway_response_bytes_total",
	},
	{
		kialiName: "tcp_received",
		promName:  "agentgateway_downstream_sent_bytes_total",
	},
	{
		kialiName: "tcp_sent",
		promName:  "agentgateway_downstream_received_bytes_total",
	},
	{
		kialiName: "tcp_opened",
		promName:  "agentgateway_downstream_connections_total",
	},
}

func (m *agentgatewayMetric) labelsToUse(labels string, labelsError []string) []string {
	if m.useErrorLabels {
		return labelsError
	}
	return []string{labels}
}
