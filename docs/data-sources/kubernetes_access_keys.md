---
page_title: "vnpaycloud_kubernetes_access_keys Data Source - VNPayCloud"
subcategory: "Kubernetes"
description: |-
  List the access keys of a Kubernetes cluster.
---

# vnpaycloud_kubernetes_access_keys (Data Source)

Use this data source to list the access keys of a Kubernetes cluster. The kubeconfig of a key is never returned by this data source; it is only available on the `vnpaycloud_kubernetes_access_key` resource right after it is created.

## Example Usage

```hcl
data "vnpaycloud_kubernetes_access_keys" "example" {
  cluster_id = vnpaycloud_kubernetes_cluster.example.id
}

output "expired_keys" {
  value = [for k in data.vnpaycloud_kubernetes_access_keys.example.access_keys : k.name if k.status == "expired"]
}
```

## Schema

### Required

- `cluster_id` (String) The ID of the cluster to list access keys for.

### Optional

- `include_revoked` (Boolean) When `true`, also return keys that have been revoked. Defaults to `false`.

### Read-Only

- `access_keys` (List of Object) The access keys of the cluster, newest first. Each element has:
  - `id` (String) The ID of the access key.
  - `name` (String) The name of the access key.
  - `role` (String) The bound role name, e.g. `edit`.
  - `namespaces` (List of String) The namespaces the key is scoped to (empty for a cluster-wide key).
  - `is_cluster_role_binding` (Boolean) Whether the key applies across the whole cluster.
  - `expires_at` (String) When the key expires, in ISO 8601 format.
  - `status` (String) The current status: `active`, `expired`, or `revoked`.
  - `created_at` (String) The creation timestamp, in ISO 8601 format.
