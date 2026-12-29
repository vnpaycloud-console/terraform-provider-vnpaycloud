package kubernetesaccesskey

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"terraform-provider-vnpaycloud/vnpaycloud/config"
	"terraform-provider-vnpaycloud/vnpaycloud/dto"
	"terraform-provider-vnpaycloud/vnpaycloud/helper/client"
)

func DataSourceKubernetesAccessKeys() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceKubernetesAccessKeysRead,
		Schema: map[string]*schema.Schema{
			"cluster_id": {
				Type:     schema.TypeString,
				Required: true,
			},
			"include_revoked": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  false,
			},
			"access_keys": {
				Type:     schema.TypeList,
				Computed: true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"id":                      {Type: schema.TypeString, Computed: true},
						"name":                    {Type: schema.TypeString, Computed: true},
						"role":                    {Type: schema.TypeString, Computed: true},
						"namespaces":              {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}},
						"is_cluster_role_binding": {Type: schema.TypeBool, Computed: true},
						"expires_at":              {Type: schema.TypeString, Computed: true},
						"status":                  {Type: schema.TypeString, Computed: true},
						"created_at":              {Type: schema.TypeString, Computed: true},
					},
				},
			},
		},
	}
}

func dataSourceKubernetesAccessKeysRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	cfg := meta.(*config.Config)
	clusterID := d.Get("cluster_id").(string)

	path := client.ApiPath.KubernetesAccessKeys(cfg.ProjectID, clusterID)
	if d.Get("include_revoked").(bool) {
		path += "?include_revoked=true"
	}

	listResp := &dto.ListKubernetesAccessKeysResponse{}
	_, err := cfg.Client.Get(ctx, path, listResp, nil)
	if err != nil {
		return diag.Errorf("Error listing vnpaycloud_kubernetes_access_keys: %s", err)
	}

	keys := make([]map[string]interface{}, 0, len(listResp.AccessKeys))
	for _, k := range listResp.AccessKeys {
		keys = append(keys, map[string]interface{}{
			"id":                      k.ID,
			"name":                    k.Name,
			"role":                    k.Role,
			"namespaces":              k.Namespaces,
			"is_cluster_role_binding": k.IsClusterRoleBinding,
			"expires_at":              k.ExpiresAt,
			"status":                  k.Status,
			"created_at":              k.CreatedAt,
		})
	}

	d.SetId(fmt.Sprintf("kubernetes-access-keys-%s-%s", cfg.ProjectID, clusterID))
	d.Set("access_keys", keys)

	return nil
}
