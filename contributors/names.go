package contributors

const (
	// NameAgentgateway is the telemetry contributor name for Istio agentgateway proxies.
	NameAgentgateway = "agentgateway"
)

// AgentgatewayRequestsMetric is the primary HTTP counter scraped from agentgateway proxies.
const AgentgatewayRequestsMetric = "agentgateway_requests_total"
