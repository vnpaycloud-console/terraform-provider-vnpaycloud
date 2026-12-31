---
page_title: "vnpaycloud_kubernetes_access_key Resource - VNPayCloud"
subcategory: "Kubernetes"
description: |-
  Creates a long-lived access key (kubeconfig) for a Kubernetes cluster, bound to a role.
---

# vnpaycloud_kubernetes_access_key (Resource)

Manages a Kubernetes access key: a long-lived credential for a cluster, bound to one of the cluster roles and returned as a ready-to-use kubeconfig. Access keys are meant for automation such as CI/CD pipelines, where an interactive login is not possible.

Each cluster is seeded with the default cluster roles `cluster-admin`, `admin`, `edit`, and `view`; reference one by name via the `role` attribute. Use the `vnpaycloud_kubernetes_roles` data source to discover the roles available in a cluster.

The scope of the key depends on `namespaces`:

- Omit `namespaces` — the role applies across the whole cluster.
- Set `namespaces` — the role applies only inside the listed namespaces (up to 20). The same key works in every listed namespace. Permissions on cluster-wide objects such as nodes are not granted in this mode.

Not every role accepts both scopes:

| Role | `namespaces` |
|---|---|
| `cluster-admin` | Must be omitted — cluster-wide only |
| `admin`, `edit` | Required — at least one namespace |
| `view` | Optional |

A combination that breaks these rules is rejected at plan time.

The kubeconfig is returned **only once**, when the key is created, and is stored in the Terraform state as the sensitive attributes `kubeconfig` and `kubeconfig_b64`. It cannot be read back later, so a key brought in with `terraform import` has an empty kubeconfig.

All attributes are immutable — changing any of them replaces the key. Destroying the resource revokes the key immediately.

~> **Sensitive data** The kubeconfig grants access to the cluster with the permissions of the bound role. Both `kubeconfig` and `kubeconfig_b64` are marked sensitive; protect your state file and any file you write them to.

## Example Usage

### Cluster-wide key

```hcl
resource "vnpaycloud_kubernetes_access_key" "viewer" {
  cluster_id = vnpaycloud_kubernetes_cluster.example.id
  name       = "monitoring"
  role       = "view"
  ttl_days   = 180
}
```

### Namespace-scoped key

```hcl
resource "vnpaycloud_kubernetes_access_key" "ci" {
  cluster_id = vnpaycloud_kubernetes_cluster.example.id
  name       = "gitlab-ci"
  role       = "edit"
  namespaces = ["app", "api"]
  ttl_days   = 90
}

resource "local_sensitive_file" "ci_kubeconfig" {
  content  = vnpaycloud_kubernetes_access_key.ci.kubeconfig
  filename = "${path.module}/gitlab-ci.kubeconfig"
}
```

## Schema

### Required

- `cluster_id` (String, ForceNew) The ID of the cluster to create the access key in.
- `name` (String, ForceNew) The name of the access key. 3 to 40 characters: lowercase letters, digits and `-`, starting and ending with a letter or digit. Must be unique among the active access keys of the cluster.
- `role` (String, ForceNew) The cluster role name to bind. Must be one of the cluster roles seeded in the cluster (`cluster-admin`, `admin`, `edit`, `view`); an unknown name is rejected. List the valid names with the `vnpaycloud_kubernetes_roles` data source.

### Optional

- `namespaces` (List of String, ForceNew) The namespaces to scope the role to, up to 20, without duplicates. Each namespace must **already exist** in the cluster; a non-existent namespace is rejected with a clear error. The first namespace is set as the default namespace of the kubeconfig. Omit for a cluster-wide key. Required for `admin` and `edit`; not allowed for `cluster-admin`.
- `ttl_days` (Number, ForceNew) How long the key stays valid, in days. One of `30`, `90`, `180`, `360`. Defaults to `90`.
- `is_private_access` (Boolean, ForceNew) When `true`, the kubeconfig points at the cluster's private API endpoint (for access within the VPC). Defaults to `false`.

### Read-Only

- `id` (String) The ID of the access key.
- `kubeconfig` (String, Sensitive) The kubeconfig YAML, ready to write to a file. Only available after create.
- `kubeconfig_b64` (String, Sensitive) The kubeconfig, base64-encoded. Only available after create.
- `is_cluster_role_binding` (Boolean) Whether the key applies across the whole cluster (`true`) or only inside `namespaces` (`false`).
- `expires_at` (String) When the key expires, in ISO 8601 format.
- `status` (String) The current status of the key: `active` or `expired`. An expired key no longer authenticates; replace it with `terraform apply -replace`.
- `created_at` (String) The creation timestamp, in ISO 8601 format.

## Import

An access key is scoped to its cluster, so it is imported using `<cluster_id>/<access_key_id>`:

```shell
terraform import vnpaycloud_kubernetes_access_key.example <cluster_id>/<access-key-id>
```

The kubeconfig is not returned on import.
