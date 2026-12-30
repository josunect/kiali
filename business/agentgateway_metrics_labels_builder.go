package business

import (
	"fmt"
	"strings"
)

// AgentgatewayMetricsLabelsBuilder builds Prometheus label matchers for agentgateway_* metrics.
type AgentgatewayMetricsLabelsBuilder struct {
	labelsKV []string
}

func NewAgentgatewayMetricsLabelsBuilder(gatewayResource string) *AgentgatewayMetricsLabelsBuilder {
	b := &AgentgatewayMetricsLabelsBuilder{}
	if gatewayResource != "" {
		b.labelsKV = append(b.labelsKV, fmt.Sprintf(`gateway="%s"`, gatewayResource))
	}
	return b
}

func (b *AgentgatewayMetricsLabelsBuilder) Build() string {
	if len(b.labelsKV) == 0 {
		return "{}"
	}
	return "{" + strings.Join(b.labelsKV, ",") + "}"
}

func (b *AgentgatewayMetricsLabelsBuilder) BuildForErrors() []string {
	errLabels := append(b.labelsKV, fmt.Sprintf(`status=~"%s"`, agentgatewayStatusErrorRegex))
	return []string{"{" + strings.Join(errLabels, ",") + "}"}
}
