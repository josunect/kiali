# Graph Telemetry Contributors (Agentgateway)

1. [Summary](#summary)
2. [Motivation](#motivation)
   1. [Why not Extensions API](#why-not-extensions-api)
   2. [Why contributors](#why-contributors)
3. [Implementation](#implementation)
4. [Configuration](#configuration)
5. [Non-Goals](#non-goals)

# Summary

Add **graph telemetry contributors**: optional, Prometheus-backed plugins that extend the Istio graph vendor **without** growing the core `populateTrafficMap` query matrix. The first contributor integrates **Istio agentgateway** (`agentgateway_*` metrics, Gateway API classes `istio-agentgateway` / `istio-agentgateway-waypoint`) into the same `trafficMap` and `addTraffic` pipeline as canonical `istio_*` telemetry.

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

## Why contributors

Contributors are a **metrics extension point** for the graph:

- Run after namespace Istio Prom queries, **before** appenders (`runTelemetryContributors` in `buildNamespaceTrafficMap`).
- Reuse Istio vendor **`addTraffic` / `addNode`** (inject, waypoint flags, dedup hashes)—not `ExtensionsAppender.addTraffic`.
- **Scalable**: new `telemetryContributor` + registry entry in Go.
- **Configurable**: `kiali_feature_flags.graph_telemetry.contributors` (`enabled`, `match.detect_via_metrics`, `match.gateway_class_names`).
- Kept **outside** core `populateTrafficMap` so clusters without agentgateway pay no query cost.

Not user-defined PromQL in YAML; each source remains first-party code (same trade-off as appenders).

# Implementation

**Orchestration**

- `graph/telemetry/istio/telemetry_contributor.go`: `telemetryContributor` interface, `runTelemetryContributors`, shared `contributorMatch` (GatewayClass + metric presence).
- Hook: `graph/telemetry/istio/istio.go` → end of `buildNamespaceTrafficMap`.

**Agentgateway contributor** (`telemetry_contributor_agentgateway.go`)

1. Query: `sum(rate(agentgateway_requests_total{gateway=~"ns/.*"}[range])) by (gateway,backend,status,protocol,method,route)`.
2. Parse `gateway` → source workload; `backend` → Service host.
3. `addAgentgatewayServiceDestTraffic` → `appender.WorkloadsForService` (Service selector, else app-name fallback) → per-workload `addTraffic` with `injectAgentgatewayServiceNode` (aligned with `InjectServiceNodes`; skip inject when source/dest is waypoint).
4. Waypoint: bucket HTTP by `destination_service_name`; merge with ztunnel `istio_tcp_sent_bytes_total` (`app=ztunnel`, `reporter=source`, `destination_workload=~".*waypoint.*"`) for workload → service edges.

**Other code**

- `graph/telemetry/istio/appender/appender.go`: `WorkloadsForService`.
- `business/agentgateway_metrics*.go`: workload metrics when `agentgateway_requests_total{gateway="ns/workload"}` exists.
- `graph/telemetry/istio/appender/ambient.go`: backward slice when removing waypoint reverse edges (regression with many contributor edges).

**Config types** (`config/config.go`): `GraphTelemetryConfig`, `GraphTelemetryContributorConfig`, `GraphTelemetryContributorMatch`; `EffectiveGraphTelemetryContributors()` supplies default `agentgateway` contributor when the list is empty.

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

- `name` must match `defaultTelemetryContributors()` (currently `agentgateway`).
- `detect_via_metrics`: namespace has `agentgateway_requests_total{gateway="<namespace>/.*"}`.
- `gateway_class_names`: OR match against Gateway API `GatewayClassName` in the namespace.

If `contributors` is omitted, defaults above apply. Prometheus must scrape agentgateway metrics from Istio. No `extensions[]` / `kiali_ext_*` changes.

# Non-Goals

- Declarative PromQL / label-mapping profiles in config.
- Primary integration via recording rules to `istio_*` or `kiali_ext_*`.
- Extending the Extensions appender for native agentgateway.