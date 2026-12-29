package dto

// KubernetesAccessKey matches the backend KubernetesAccessKey proto message: a long-lived
// service account token bound to a role in a cluster.
type KubernetesAccessKey struct {
	ID                   string   `json:"id"`
	ClusterID            string   `json:"clusterId"`
	Name                 string   `json:"name"`
	Role                 string   `json:"role"`
	Namespaces           []string `json:"namespaces"`
	IsClusterRoleBinding bool     `json:"isClusterRoleBinding"`
	ExpiresAt            string   `json:"expiresAt"`
	Status               string   `json:"status"`
	CreatedAt            string   `json:"createdAt"`
}

// CreateKubernetesAccessKeyRequest matches the backend CreateKubernetesAccessKeyRequest proto message.
// project_id and cluster_id are passed via the URL path.
type CreateKubernetesAccessKeyRequest struct {
	Name            string   `json:"name"`
	Role            string   `json:"role"`
	Namespaces      []string `json:"namespaces,omitempty"`
	TTLDays         int      `json:"ttlDays"`
	IsPrivateAccess bool     `json:"isPrivateAccess,omitempty"`
}

// KubernetesAccessKeyResponse matches the backend KubernetesAccessKeyResponse proto message.
// KubeconfigB64 is only returned by create.
type KubernetesAccessKeyResponse struct {
	AccessKey     KubernetesAccessKey `json:"accessKey"`
	KubeconfigB64 string              `json:"kubeconfigB64"`
}

// ListKubernetesAccessKeysResponse matches the backend ListKubernetesAccessKeysResponse proto message.
type ListKubernetesAccessKeysResponse struct {
	AccessKeys []KubernetesAccessKey `json:"accessKeys"`
}
