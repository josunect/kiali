package istio

import (
	"fmt"
	"strings"
	"time"

	"github.com/kiali/kiali/config"
	telcontrib "github.com/kiali/kiali/contributors"
	"github.com/kiali/kiali/graph"
	"github.com/kiali/kiali/graph/telemetry/istio/appender"
	"github.com/kiali/kiali/log"
	"github.com/kiali/kiali/models"
)

type agentgatewayBackendTraffic struct {
	code     string
	flags    string
	host     string
	protocol string
	val      float64
}

type agentgatewayTelemetryContributor struct{}

func (agentgatewayTelemetryContributor) name() string {
	return telcontrib.NameAgentgateway
}

func (agentgatewayTelemetryContributor) applies(c *telemetryContributorContext, cfg config.GraphTelemetryContributorConfig) bool {
	if c == nil || c.globalInfo == nil {
		return false
	}
	hasMetrics := telcontrib.NamespaceHasAgentgatewayMetrics(c.ctx, c.globalInfo.PromClient, c.namespace)
	classes := namespaceGatewayClassNames(c.ctx, c.globalInfo, c.cluster, c.namespace)
	return telcontrib.Match(cfg.Match, classes, hasMetrics)
}

func (agentgatewayTelemetryContributor) contribute(c *telemetryContributorContext) error {
	contributeAgentgatewayHTTPTraffic(c)
	return nil
}

func defaultTelemetryContributors() map[string]telemetryContributor {
	return map[string]telemetryContributor{
		telcontrib.NameAgentgateway: agentgatewayTelemetryContributor{},
	}
}

func contributeAgentgatewayHTTPTraffic(c *telemetryContributorContext) {
	if c.o.Rates.Http != graph.RateRequests && c.o.Rates.Grpc != graph.RateRequests {
		return
	}

	zl := log.FromContext(c.ctx)
	promApi := c.globalInfo.PromClient.API()
	duration := c.o.Namespaces[c.namespace].Duration
	idleCondition := "> 0"
	if c.o.IncludeIdleEdges {
		idleCondition = ""
	}

	groupBy := "gateway,backend,status,protocol,method,route"
	query := fmt.Sprintf(`sum(rate(%s{gateway=~"%s/.*"} [%vs])) by (%s) %s`,
		telcontrib.AgentgatewayRequestsMetric,
		c.namespace,
		int(duration.Seconds()),
		groupBy,
		idleCondition)

	vector := graph.PromQuery(c.ctx, query, time.Unix(c.o.QueryTime, 0), promApi, c.globalInfo.Conf)
	if len(vector) == 0 {
		return
	}

	cluster := config.GetSafeClusterName(c.cluster)
	waypointBackendHTTP := make(map[string][]agentgatewayBackendTraffic)

	for _, s := range vector {
		val := float64(s.Value)
		m := s.Metric

		lGateway, okGateway := m["gateway"]
		lBackend, okBackend := m["backend"]
		lStatus, okStatus := m["status"]
		if !okGateway || !okBackend || !okStatus {
			zl.Trace().Msgf("Skipping agentgateway series, missing gateway/backend/status labels: %s", m.String())
			continue
		}

		gwNs, gwName, ok := parseAgentgatewayGateway(string(lGateway))
		if !ok || gwNs != c.namespace {
			continue
		}
		destSvcName, destSvcNs, ok := parseAgentgatewayBackend(string(lBackend))
		if !ok || destSvcNs != c.namespace {
			continue
		}

		protocol := graph.HTTP.Name
		if lProtocol, protocolOk := m["protocol"]; protocolOk {
			if p := strings.ToLower(string(lProtocol)); p == "grpc" || p == "grpc-web" {
				protocol = graph.GRPC.Name
			}
		}
		code := string(lStatus)
		flags := ""
		if lReason, reasonOk := m["reason"]; reasonOk && string(lReason) != "Upstream" {
			flags = string(lReason)
		}

		host := fmt.Sprintf("%s.%s.svc.cluster.local", destSvcName, destSvcNs)
		isWaypoint := config.IsWaypoint(map[string]string{config.GatewayLabel: gwName}) ||
			strings.Contains(strings.ToLower(gwName), config.Waypoint)

		addAgentgatewayServiceDestTraffic(c, val, protocol, code, flags, host,
			cluster, gwNs, "", gwName, "", "",
			cluster, destSvcNs, destSvcName, isWaypoint, false)

		if isWaypoint {
			waypointBackendHTTP[destSvcName] = append(waypointBackendHTTP[destSvcName], agentgatewayBackendTraffic{
				code:     code,
				flags:    flags,
				host:     host,
				protocol: protocol,
				val:      val,
			})
		}
	}

	contributeAgentgatewayZtunnelWorkloadHTTPTraffic(c, cluster, waypointBackendHTTP)
}

func contributeAgentgatewayZtunnelWorkloadHTTPTraffic(c *telemetryContributorContext, cluster string, waypointBackendHTTP map[string][]agentgatewayBackendTraffic) {
	if len(waypointBackendHTTP) == 0 {
		return
	}

	duration := c.o.Namespaces[c.namespace].Duration
	idleCondition := "> 0"
	if c.o.IncludeIdleEdges {
		idleCondition = ""
	}

	groupBy := "source_cluster,source_workload_namespace,source_workload,source_canonical_service,source_canonical_revision,destination_service_name,destination_workload,response_flags"
	ztunnelQuery := fmt.Sprintf(`sum(rate(istio_tcp_sent_bytes_total{app="ztunnel",reporter="source",source_workload_namespace="%s",destination_service_namespace="%s",destination_workload=~".*waypoint.*"} [%vs])) by (%s) %s`,
		c.namespace,
		c.namespace,
		int(duration.Seconds()),
		groupBy,
		idleCondition)

	vector := graph.PromQuery(c.ctx, ztunnelQuery, time.Unix(c.o.QueryTime, 0), c.globalInfo.PromClient.API(), c.globalInfo.Conf)
	for _, s := range vector {
		if float64(s.Value) <= 0 && !c.o.IncludeIdleEdges {
			continue
		}
		m := s.Metric

		lSourceWlNs, okSourceWlNs := m["source_workload_namespace"]
		lSourceWl, okSourceWl := m["source_workload"]
		lSourceApp, okSourceApp := m["source_canonical_service"]
		lSourceVer, okSourceVer := m["source_canonical_revision"]
		lDestSvcName, okDestSvc := m["destination_service_name"]
		if !okSourceWlNs || !okSourceWl || !okSourceApp || !okSourceVer || !okDestSvc {
			continue
		}

		destSvcName := string(lDestSvcName)
		backendTraffic, ok := waypointBackendHTTP[destSvcName]
		if !ok {
			continue
		}

		sourceCluster := cluster
		if lSourceCluster, ok := m["source_cluster"]; ok && string(lSourceCluster) != "" {
			sourceCluster = string(lSourceCluster)
		}
		sourceWlNs := string(lSourceWlNs)
		sourceWl := string(lSourceWl)
		sourceApp := string(lSourceApp)
		sourceVer := string(lSourceVer)
		flags := ""
		if lFlags, flagsOk := m["response_flags"]; flagsOk {
			flags = string(lFlags)
		}

		for _, bt := range backendTraffic {
			edgeFlags := flags
			if bt.flags != "" {
				edgeFlags = bt.flags
			}
			addAgentgatewayServiceDestTraffic(c, bt.val, bt.protocol, bt.code, edgeFlags, bt.host,
				sourceCluster, sourceWlNs, "", sourceWl, sourceApp, sourceVer,
				cluster, c.namespace, destSvcName, false, false)
		}
	}
}

func addAgentgatewayServiceDestTraffic(c *telemetryContributorContext, val float64, protocol, code, flags, host string,
	sourceCluster, sourceWlNs, sourceSvc, sourceWl, sourceApp, sourceVer string,
	destCluster, destSvcNs, destSvcName string, sourceIsWaypoint, destIsWaypoint bool) {

	workloads := appender.WorkloadsForService(destCluster, destSvcNs, destSvcName, c.globalInfo)
	if len(workloads) == 0 {
		inject := injectAgentgatewayServiceNode(c.o, destCluster, destSvcNs, destSvcName, graph.Unknown, sourceIsWaypoint, destIsWaypoint)
		addTraffic(c.ctx, c.trafficMap, telcontrib.AgentgatewayRequestsMetric, inject, val, protocol, code, flags, host,
			sourceCluster, sourceWlNs, sourceSvc, sourceWl, sourceApp, sourceVer,
			destCluster, destSvcNs, destSvcName, destSvcNs, graph.Unknown, destSvcName, graph.Unknown,
			sourceIsWaypoint, destIsWaypoint, c.o)
		return
	}

	valEach := val
	if len(workloads) > 1 {
		valEach = val / float64(len(workloads))
	}

	for _, wl := range workloads {
		destWl, destApp, destVer := agentgatewayDestWorkloadIdentity(wl, c.globalInfo.Conf)
		inject := injectAgentgatewayServiceNode(c.o, destCluster, destSvcNs, destSvcName, destWl, sourceIsWaypoint, destIsWaypoint)
		addTraffic(c.ctx, c.trafficMap, telcontrib.AgentgatewayRequestsMetric, inject, valEach, protocol, code, flags, host,
			sourceCluster, sourceWlNs, sourceSvc, sourceWl, sourceApp, sourceVer,
			destCluster, destSvcNs, destSvcName, destSvcNs, destWl, destApp, destVer,
			sourceIsWaypoint, destIsWaypoint, c.o)
	}
}

func injectAgentgatewayServiceNode(o graph.TelemetryOptions, destCluster, destSvcNs, destSvcName, destWl string, sourceIsWaypoint, destIsWaypoint bool) bool {
	if !o.InjectServiceNodes || !graph.IsOK(destSvcName) || destSvcName == graph.PassthroughCluster {
		return false
	}
	_, destNodeType, err := graph.Id(destCluster, destSvcNs, destSvcName, destSvcNs, destWl, "", "", o.GraphType)
	if err != nil {
		return false
	}
	return graph.NodeTypeService != destNodeType && !sourceIsWaypoint && !destIsWaypoint
}

func agentgatewayDestWorkloadIdentity(wl models.WorkloadListItem, conf *config.Config) (destWl, destApp, destVer string) {
	destWl = wl.Name
	destApp = graph.Unknown
	destVer = graph.Unknown
	if conf == nil {
		return destWl, destApp, destVer
	}
	if appLabelName, found := conf.GetAppLabelName(wl.Labels); found {
		destApp = wl.Labels[appLabelName]
	}
	if verLabelName, found := conf.GetVersionLabelName(wl.Labels); found {
		destVer = wl.Labels[verLabelName]
	}
	return destWl, destApp, destVer
}

func parseAgentgatewayGateway(gateway string) (namespace, name string, ok bool) {
	parts := strings.SplitN(gateway, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func parseAgentgatewayBackend(backend string) (service, namespace string, ok bool) {
	host, _, found := strings.Cut(backend, ":")
	if !found {
		host = backend
	}
	parts := strings.Split(host, ".")
	if len(parts) < 3 || parts[1] == "" {
		return "", "", false
	}
	if len(parts) >= 3 && parts[2] == "svc" {
		return parts[0], parts[1], true
	}
	return "", "", false
}
