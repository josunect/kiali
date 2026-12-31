package agentgateway

import (
	"fmt"
	"strings"
)

// LabelsBuilder builds Prometheus label matchers for agentgateway_* metrics.
type LabelsBuilder struct {
	labelsKV []string
}

func NewLabelsBuilder(gatewayResource string) *LabelsBuilder {
	b := &LabelsBuilder{}
	if gatewayResource != "" {
		b.labelsKV = append(b.labelsKV, fmt.Sprintf(`gateway="%s"`, gatewayResource))
	}
	return b
}

func (b *LabelsBuilder) Build() string {
	if len(b.labelsKV) == 0 {
		return "{}"
	}
	return "{" + strings.Join(b.labelsKV, ",") + "}"
}

func (b *LabelsBuilder) BuildForErrors() []string {
	errLabels := append(b.labelsKV, fmt.Sprintf(`status=~"%s"`, statusErrorRegex))
	return []string{"{" + strings.Join(errLabels, ",") + "}"}
}
