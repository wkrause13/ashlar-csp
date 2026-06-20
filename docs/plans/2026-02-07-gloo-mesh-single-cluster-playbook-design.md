# Gloo Mesh Single Cluster Playbook Design

## Overview

Add a playbook for setting up Gloo Mesh (Gloo Platform APIs) with Istio in a single-cluster environment. This covers the full getting-started flow: meshctl install, Gloo Operator deployment, and Istio creation via ServiceMeshController.

## Decisions

- **Single combined playbook** — Gloo Mesh + Istio in one playbook (not split)
- **Versions**: 2.8, 2.9, 2.10, 2.11 (n-3 support)
- **License key**: Template variable `{{ license_key }}`
- **No declared dependencies** — meshctl installed as first step, helm/kubectl assumed
- **Verify**: `meshctl check` + istiod pod running
- **Version-aware defaults** — New `defaults` schema field maps Gloo Mesh version to default Istio and Gloo Operator versions

## Version Compatibility Matrix

| Gloo Mesh | Default Istio | Min Gloo Operator |
|-----------|--------------|-------------------|
| 2.8       | 1.25         | 0.2.0             |
| 2.9       | 1.26         | 0.2.5             |
| 2.10      | 1.27         | 0.3.0             |
| 2.11      | 1.28         | 0.4.1             |

Source: https://docs.solo.io/gloo-mesh-enterprise/main/reference/version/versions/

Users may override `istio_version` and `gloo_operator_version` to use a different supported combination.

## Changes

### 1. New file: `playbooks/gloo-mesh/single-cluster.yaml`

```yaml
name: single-cluster
product: gloo-mesh
versions: ["2.8", "2.9", "2.10", "2.11"]
description: Single cluster Gloo Mesh (Gloo Platform APIs) with Istio via Gloo Operator
defaults:
  "2.8":
    istio_version: "1.25"
    gloo_operator_version: "0.2.0"
  "2.9":
    istio_version: "1.26"
    gloo_operator_version: "0.2.5"
  "2.10":
    istio_version: "1.27"
    gloo_operator_version: "0.3.0"
  "2.11":
    istio_version: "1.28"
    gloo_operator_version: "0.4.1"
install:
  - curl -sL https://run.solo.io/meshctl/install | GLOO_MESH_VERSION=v{{ version }} sh -
  - export PATH=$HOME/.gloo-mesh/bin:$PATH
  - meshctl install --profiles gloo-mesh-enterprise-single,ratelimit,extauth --set common.cluster=main --set glooMgmtServer.createGlobalWorkspace=true --set licensing.glooMeshLicenseKey={{ license_key }}
  - helm install gloo-operator oci://us-docker.pkg.dev/solo-public/gloo-operator-helm/gloo-operator --version {{ gloo_operator_version }} -n gloo-mesh --create-namespace --set manager.env.SOLO_ISTIO_LICENSE_KEY={{ license_key }}
setup:
  - |
    kubectl apply -n gloo-mesh -f -<<EOF
    apiVersion: operator.gloo.solo.io/v1
    kind: ServiceMeshController
    metadata:
      name: managed-istio
      labels:
        app.kubernetes.io/name: managed-istio
    spec:
      dataplaneMode: Sidecar
      installNamespace: istio-system
      version: {{ istio_version }}
    EOF
  - kubectl wait --for=condition=Available deployment/istiod-gloo -n istio-system --timeout=120s
verify:
  - command: meshctl check
    expect: "Gloo deployment status"
  - command: kubectl get pods -n istio-system -l app=istiod --no-headers
    expect: "Running"
```

### 2. Modified: `internal/reproduction/playbook.go`

Add `Defaults` field to `Playbook` struct:

```go
type Playbook struct {
    Name         string                       `yaml:"name" json:"name"`
    Product      string                       `yaml:"product" json:"product"`
    Versions     []string                     `yaml:"versions" json:"versions"`
    Description  string                       `yaml:"description" json:"description"`
    Dependencies map[string]string            `yaml:"dependencies,omitempty" json:"dependencies,omitempty"`
    Defaults     map[string]map[string]string `yaml:"defaults,omitempty" json:"defaults,omitempty"`
    Install      []string                     `yaml:"install" json:"install"`
    Setup        []string                     `yaml:"setup" json:"setup"`
    Verify       []VerifyStep                 `yaml:"verify" json:"verify"`
}
```

This is backwards-compatible — existing playbooks without `defaults` parse identically.

### 3. Modified: Template rendering logic

Wherever `{{ version }}` substitution currently happens (in the reproduction job runner), add defaults resolution:

1. Look up the selected version in `playbook.Defaults[version]`
2. For each key-value pair, if the template variable is not already set by the user, use the default
3. Then proceed with normal `{{ variable }}` substitution

This ensures user-provided values always take precedence over defaults.
