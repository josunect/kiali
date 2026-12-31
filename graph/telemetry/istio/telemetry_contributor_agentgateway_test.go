package istio

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAgentgatewayBackend(t *testing.T) {
	svc, ns, ok := parseAgentgatewayBackend("productpage.bookinfo.svc.cluster.local:9080")
	require.True(t, ok)
	assert.Equal(t, "productpage", svc)
	assert.Equal(t, "bookinfo", ns)
}

func TestParseAgentgatewayGateway(t *testing.T) {
	ns, name, ok := parseAgentgatewayGateway("bookinfo/bookinfo-gateway")
	require.True(t, ok)
	assert.Equal(t, "bookinfo", ns)
	assert.Equal(t, "bookinfo-gateway", name)
}
