# Graph Telemetry Contributors (Agentgateway)

1. [Summary](#summary)
2. [Motivation](#motivation)
   1. [Why not Extensions API](#why-not-extensions-api)
   2. [Why not a new TelemetryVendor](#why-not-a-new-telemetryvendor)
   3. [Why contributors](#why-contributors)
3. [Diagrams](#diagrams)
4. [Implementation](#implementation)
5. [Configuration](#configuration)
6. [Non-Goals](#non-goals)

# Summary

Add **telemetry contributors**: optional, Prometheus-backed plugins registered in Go, configured under `kiali_feature_flags.graph_telemetry.contributors`. They extend the Istio stack for **graph** (`trafficMap` / `addTraffic`) and/or **workload metrics** (`GetMetrics`). The first contributor integrates **Istio agentgateway** (`agentgateway_*`, Gateway API classes `istio-agentgateway` / `istio-agentgateway-waypoint`).

# Motivation

Istio ambient with agentgateway exposes HTTP telemetry on `agentgateway_requests_total` (`gateway`, `backend`, `status`, …), not on destination-reported `istio_requests_total` with `destination_workload` / canonical revision labels.

Gateway and waypoint implementations are **customizable** (Gateway API classes, ingress vs waypoint controllers). Kiali cannot encode every proxy label schema in the monolithic Istio vendor path.

Kiali already has the **Extensions API** ([extensions KEP](../extensions/proposal.md)): `kiali_ext_*` metrics, `extensions[]` config, **finalizer** appender, external roots (`source_is_root`), `IsExtension` service nodes.

## Why not Extensions API

| Extensions API | Native agentgateway |
|----------------|-------------------|
| `kiali_ext_requests_total{extension="…"}` (integrator-emitted) | `agentgateway_requests_total` (Istio proxy) |
| `source_cluster/namespace/name`, `dest_*`, `source_is_root` | `gateway=ns/name`, `backend=svc.ns.svc:port` |
| Finalizer; external systems anchored to mesh | Mesh infra (ingress/waypoint workloads) |
| Service-level `graph.Id` only | Versioned-app workloads, `InjectServiceNodes`, `IsWaypoint` / ambient |

Extensions target **third-party** telemetry hung on the mesh. Agentgateway is **first-party mesh plumbing**. Mapping only via Extensions loses (unless heavily custom recording rules): workload/version edges, service inject chains, waypoint semantics, and east-west client paths (ztunnel + waypoint correlation). Extensions also do not cover workload detail metrics (`agentgateway_*` on the metrics API).

## Why not a new TelemetryVendor

Kiali exposes a single `telemetryVendor` per graph request (only `istio` is supported today). A separate vendor would imply a full alternate `BuildNamespacesTrafficMap` plus merge with Istio appenders/`GlobalInfo`, or replacing Istio entirely. Agentgateway coexists with `istio_*` in the same namespaces (e.g. ztunnel TCP + agentgateway HTTP); it is complementary telemetry within the Istio mesh, not a different mesh. Contributors extend the Istio vendor’s `trafficMap` via shared `addTraffic` instead of duplicating the vendor pipeline or multiplying vendors per Gateway API implementation.

## Why contributors

Contributors are a **first-party extension point** (graph + metrics share config and namespace match helpers):

- **Graph**: after namespace Istio Prom queries, **before** appenders (`runTelemetryContributors` in `buildNamespaceTrafficMap`); reuse **`addTraffic` / `addNode`**.
- **Metrics**: `MetricsService.GetMetrics` delegates to `business/metrics/contributors` before the default `istio_*` path.
- **Shared**: `contributors/` package (`Match`, Prometheus probes, contributor name constants).
- **Scalable**: new contributor = Go registry entries in graph and business; **configurable** via the same contributor list (`enabled`, `graph`, `metrics`, `match`).

Not user-defined PromQL in YAML; each source remains first-party code (same trade-off as appenders).

# Diagrams

Gateway API **GatewayClass** resources for Istio agentgateway (used in `match.gateway_class_names`):

![Istio agentgateway GatewayClass](agetngatewayclass.png "istio-agentgateway GatewayClass")

**Ingress** (`istio-agentgateway`): external traffic into the mesh via `agentgateway_requests_total` on the ingress gateway workload.

![Agentgateway ingress graph](agent-gateway.png "Bookinfo graph with agentgateway ingress")

**Waypoint** (`istio-agentgateway-waypoint`): L7 on the waypoint; contributor correlates waypoint HTTP `backend` labels with ztunnel TCP for client workload edges.

![Agentgateway waypoint graph](agenty-gateway-waypoint.png "Bookinfo graph with agentgateway waypoint")

# Implementation

**Shared (`contributors/`)**

- `Match`, `NamespaceHasAgentgatewayMetrics`, `GatewayHasAgentgatewayMetrics`, `NameAgentgateway`, `AgentgatewayRequestsMetric`.

**Graph (`graph/telemetry/istio/`)**

- `telemetry_contributor.go`: orchestration; skips contributors with `GraphEnabled() == false`.
- `telemetry_contributor_agentgateway.go`: Prom queries, `WorkloadsForService`, ztunnel correlation, `addTraffic`.
- `appender/ambient.go`: safe waypoint edge removal when many contributor edges exist.

**Workload metrics (`business/metrics/contributors/`)**

- `FetchWorkloadMetrics`: iterates `EffectiveGraphTelemetryContributors()`; first matching contributor with `MetricsEnabled()`.
- `agentgateway/`: maps `agentgateway_*` → Kiali metric names (`request_count`, histograms, TCP byte counters).

**Config (`config/config.go`)**

- `GraphTelemetryContributorConfig`: `graph` / `metrics` pointers (default **true** when `enabled`); `GraphEnabled()` / `MetricsEnabled()`.

# Configuration

```yaml
kiali_feature_flags:
  graph_telemetry:
    contributors:
      - name: agentgateway
        enabled: true
        graph: true
        metrics: true
        match:
          detect_via_metrics: true
          gateway_class_names:
            - istio-agentgateway
            - istio-agentgateway-waypoint
```

- `name`: registry key (`agentgateway` today).
- `graph` / `metrics`: omit or `true` to enable that surface; set `false` to disable graph-only or metrics-only.
- `match`: namespace scope for **graph** (`detect_via_metrics` and/or `gateway_class_names`). **Workload metrics** use per-gateway Prometheus probe `agentgateway_requests_total{gateway="ns/workload"}` when `metrics` is enabled.

Defaults when `contributors` is omitted: agentgateway enabled with graph and metrics on (see `EffectiveGraphTelemetryContributors()`).

# Non-Goals

- Declarative PromQL / label-mapping profiles in config.
- Primary integration via recording rules to `istio_*` or `kiali_ext_*`.
- Extending the Extensions appender for native agentgateway.
- A standalone `telemetryVendor` for agentgateway (or per-gateway-class vendors).