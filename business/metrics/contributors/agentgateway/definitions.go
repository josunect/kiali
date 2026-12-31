package agentgateway

const statusErrorRegex = "4..|5.."

type metricDefinition struct {
	kialiName      string
	promName       string
	isHisto        bool
	useErrorLabels bool
}

var metrics = []metricDefinition{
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

func (m *metricDefinition) labelsToUse(labels string, labelsError []string) []string {
	if m.useErrorLabels {
		return labelsError
	}
	return []string{labels}
}
