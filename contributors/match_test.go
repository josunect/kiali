package contributors

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kiali/kiali/config"
)

func TestMatchGatewayClass(t *testing.T) {
	match := Match(
		config.GraphTelemetryContributorMatch{
			GatewayClassNames: []string{config.AgentgatewayClassWaypoint},
		},
		[]string{config.AgentgatewayClassWaypoint},
		false,
	)
	assert.True(t, match)
}

func TestMatchDetectViaMetrics(t *testing.T) {
	match := Match(
		config.GraphTelemetryContributorMatch{DetectViaMetrics: true},
		nil,
		true,
	)
	assert.True(t, match)
}
