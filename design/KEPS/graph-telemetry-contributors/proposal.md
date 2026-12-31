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

Add **graph telemetry contributors**: optional, Prometheus-backed plugins registered in Go, configured under `kiali_feature_flags.graph_telemetry.contributors`. They extend the Istio graph vendor (`trafficMap` / `addTraffic`). The first contributor integrates **Istio agentgateway** (`agentgateway_*`, Gateway API classes `istio-agentgateway` / `istio-agentgateway-waypoint`).

Workload **metrics** for agentgateway gateways remain a small, separate path in `business/` (Prometheus probe on `gateway=ns/workload`); they do not use the graph contributor config.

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

Extensions target **third-party** telemetry hung on the mesh. Agentgateway is **first-party mesh plumbing**. Mapping only via Extensions loses (unless heavily custom recording rules): workload/version edges, service inject chains, waypoint semantics, and east-west client paths (ztunnel + waypoint correlation).

## Why not a new TelemetryVendor

Kiali exposes a single `telemetryVendor` per graph request (only `istio` is supported today). A separate vendor would imply a full alternate `BuildNamespacesTrafficMap` plus merge with Istio appenders/`GlobalInfo`, or replacing Istio entirely. Agentgateway coexists with `istio_*` in the same namespaces (e.g. ztunnel TCP + agentgateway HTTP); it is complementary telemetry within the Istio mesh, not a different mesh. Contributors extend the Istio vendor’s `trafficMap` via shared `addTraffic` instead of duplicating the vendor pipeline or multiplying vendors per Gateway API implementation.

## Why contributors

Contributors are a **graph extension point**:

- Run after namespace Istio Prom queries, **before** appenders (`runTelemetryContributors` in `buildNamespaceTrafficMap`); reuse **`addTraffic` / `addNode`**.
- **Shared match helpers** in `contributors/` (`Match`, namespace/gateway Prometheus probes, name constants)—also used by workload metrics probe, not by contributor registry.
- **Scalable**: new graph contributor = Go registry entry + `match` in config.

Not user-defined PromQL in YAML; each source remains first-party code.

# Diagrams

Gateway API **GatewayClass** resources for Istio agentgateway (used in `match.gateway_class_names`):

![Istio agentgateway GatewayClass](agetngatewayclass.png "istio-agentgateway GatewayClass")

**Ingress** (`istio-agentgateway`): external traffic into the mesh via `agentgateway_requests_total` on the ingress gateway workload.

![Agentgateway ingress graph](agent-gateway.png "Bookinfo graph with agentgateway ingress")

**Waypoint** (`istio-agentgateway-waypoint`): L7 on the waypoint; contributor correlates waypoint HTTP `backend` labels with ztunnel TCP for client workload edges.

![Agentgateway waypoint graph](agenty-gateway-waypoint.png "Bookinfo graph with agentgateway waypoint")

# Implementation

**Shared (`contributors/`)** — match/probe helpers for graph (and workload metrics probe only):

- `Match`, `NamespaceHasAgentgatewayMetrics`, `GatewayHasAgentgatewayMetrics`, `NameAgentgateway`, `AgentgatewayRequestsMetric`.

**Graph (`graph/telemetry/istio/`)**

- `telemetry_contributor.go`: orchestration; respects `enabled` + `match`.
- `telemetry_contributor_agentgateway.go`: Prom queries, `WorkloadsForService`, ztunnel correlation, `addTraffic`.
- `appender/ambient.go`: safe waypoint edge removal when many contributor edges exist.

**Workload metrics (`business/agentgateway_workload_metrics.go`)**

- When `GetMetrics` is workload-scoped and `GatewayHasAgentgatewayMetrics` is true, fetch `agentgateway_*` mapped to standard Kiali metric names. Independent of `graph_telemetry.contributors`.

**Config (`config/config.go`)**

- `GraphTelemetryConfig` / `GraphTelemetryContributorConfig` / `EffectiveGraphTelemetryContributors()` — graph only.

# Configuration

```yaml
kiali_feature_flags:
  graph_telemetry:
    contributors:
      - name: agentgateway
        enabled: true
        match:
          detect_via_metrics: true
          gateway_class_names:
            - istio-agentgateway
            - istio-agentgateway-waypoint
```

- `name`: registry key (`agentgateway` today).
- `match`: namespace scope (`detect_via_metrics` and/or `gateway_class_names`).

Defaults when `contributors` is omitted: agentgateway enabled (see `EffectiveGraphTelemetryContributors()`).

# Non-Goals

- Declarative PromQL / label-mapping profiles in config.
- A shared contributor registry for workload metrics (graph config does not drive metrics).
- Primary integration via recording rules to `istio_*` or `kiali_ext_*`.
- Extending the Extensions appender for native agentgateway.
- A standalone `telemetryVendor` for agentgateway.