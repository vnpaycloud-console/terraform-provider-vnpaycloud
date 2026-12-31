package kubernetesaccesskey

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"terraform-provider-vnpaycloud/vnpaycloud/config"
	"terraform-provider-vnpaycloud/vnpaycloud/dto"
	"terraform-provider-vnpaycloud/vnpaycloud/helper/client"
	"terraform-provider-vnpaycloud/vnpaycloud/util"
)

var dnsLabelRegex = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

func ResourceKubernetesAccessKey() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceKubernetesAccessKeyCreate,
		ReadContext:   resourceKubernetesAccessKeyRead,
		DeleteContext: resourceKubernetesAccessKeyDelete,
		CustomizeDiff: resourceKubernetesAccessKeyCustomizeDiff,
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, meta interface{}) ([]*schema.ResourceData, error) {
				parts := strings.SplitN(d.Id(), "/", 2)
				if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
					return nil, fmt.Errorf("invalid import ID %q, expected \"<cluster_id>/<access_key_id>\"", d.Id())
				}
				d.Set("cluster_id", parts[0])
				d.Set("is_private_access", false)
				d.SetId(parts[1])
				return []*schema.ResourceData{d}, nil
			},
		},
		Schema: map[string]*schema.Schema{
			"cluster_id": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"name": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
				ValidateFunc: validation.All(
					validation.StringLenBetween(3, 40),
					validation.StringMatch(dnsLabelRegex, "must consist of lowercase letters, digits and '-', and start and end with a letter or digit"),
				),
			},
			"role": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringIsNotEmpty,
				Description:  "The cluster role name to bind, e.g. cluster-admin, admin, edit, view.",
			},
			"namespaces": {
				Type:     schema.TypeList,
				Optional: true,
				ForceNew: true,
				MaxItems: 20,
				Elem: &schema.Schema{
					Type: schema.TypeString,
					ValidateFunc: validation.All(
						validation.StringLenBetween(1, 63),
						validation.StringMatch(dnsLabelRegex, "must be a valid namespace name"),
					),
				},
				Description: "Namespaces to scope the role to. Omit for a cluster-wide key.",
			},
			"ttl_days": {
				Type:         schema.TypeInt,
				Optional:     true,
				ForceNew:     true,
				Default:      90,
				ValidateFunc: validation.IntInSlice([]int{30, 90, 180, 360}),
			},
			"is_private_access": {
				Type:     schema.TypeBool,
				Optional: true,
				ForceNew: true,
				Default:  false,
			},

			// Computed attributes
			"kubeconfig_b64": {
				Type:      schema.TypeString,
				Computed:  true,
				Sensitive: true,
			},
			"kubeconfig": {
				Type:      schema.TypeString,
				Computed:  true,
				Sensitive: true,
			},
			"is_cluster_role_binding": {
				Type:     schema.TypeBool,
				Computed: true,
			},
			"expires_at": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"status": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"created_at": {
				Type:     schema.TypeString,
				Computed: true,
			},
		},
	}
}

func resourceKubernetesAccessKeyCustomizeDiff(ctx context.Context, d *schema.ResourceDiff, meta interface{}) error {
	if !d.NewValueKnown("role") || !d.NewValueKnown("namespaces") {
		return nil
	}
	return validateRoleNamespaces(d.Get("role").(string), len(d.Get("namespaces").([]interface{})))
}

func validateRoleNamespaces(role string, namespaceCount int) error {
	switch role {
	case "cluster-admin":
		if namespaceCount > 0 {
			return fmt.Errorf("role %q applies to the whole cluster and does not accept namespaces", role)
		}
	case "admin", "edit":
		if namespaceCount == 0 {
			return fmt.Errorf("role %q requires at least one namespace", role)
		}
	}
	return nil
}

func resourceKubernetesAccessKeyCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	cfg := meta.(*config.Config)
	clusterID := d.Get("cluster_id").(string)

	createOpts := dto.CreateKubernetesAccessKeyRequest{
		Name:            d.Get("name").(string),
		Role:            d.Get("role").(string),
		Namespaces:      expandNamespaces(d.Get("namespaces")),
		TTLDays:         d.Get("ttl_days").(int),
		IsPrivateAccess: d.Get("is_private_access").(bool),
	}

	tflog.Debug(ctx, "vnpaycloud_kubernetes_access_key create options", map[string]interface{}{"create_opts": createOpts})

	createResp := &dto.KubernetesAccessKeyResponse{}
	_, err := cfg.Client.Post(ctx, client.ApiPath.KubernetesAccessKeys(cfg.ProjectID, clusterID), createOpts, createResp, nil)
	if err != nil {
		return diag.Errorf("Error creating vnpaycloud_kubernetes_access_key: %s", err)
	}

	d.SetId(createResp.AccessKey.ID)

	// The kubeconfig comes back once, in this response, and is never readable again.
	d.Set("kubeconfig_b64", createResp.KubeconfigB64)
	if decoded, decErr := base64.StdEncoding.DecodeString(createResp.KubeconfigB64); decErr == nil {
		d.Set("kubeconfig", string(decoded))
	}

	return resourceKubernetesAccessKeyRead(ctx, d, meta)
}

func resourceKubernetesAccessKeyRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	cfg := meta.(*config.Config)
	clusterID := d.Get("cluster_id").(string)

	resp := &dto.KubernetesAccessKeyResponse{}
	_, err := cfg.Client.Get(ctx, client.ApiPath.KubernetesAccessKeyWithID(cfg.ProjectID, clusterID, d.Id()), resp, nil)
	if err != nil {
		return diag.FromErr(util.CheckNotFound(d, err, "Error retrieving vnpaycloud_kubernetes_access_key"))
	}

	tflog.Debug(ctx, "Retrieved vnpaycloud_kubernetes_access_key "+d.Id(), map[string]interface{}{"access_key": resp.AccessKey})

	key := resp.AccessKey
	d.Set("cluster_id", key.ClusterID)
	d.Set("name", key.Name)
	d.Set("role", key.Role)
	if d.Get("ttl_days").(int) == 0 {
		if days := ttlDaysBetween(key.CreatedAt, key.ExpiresAt); days > 0 {
			d.Set("ttl_days", days)
		}
	}
	if len(key.Namespaces) > 0 {
		d.Set("namespaces", key.Namespaces)
	}
	d.Set("is_cluster_role_binding", key.IsClusterRoleBinding)
	d.Set("expires_at", key.ExpiresAt)
	d.Set("status", key.Status)
	d.Set("created_at", key.CreatedAt)

	return nil
}

func resourceKubernetesAccessKeyDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	cfg := meta.(*config.Config)
	clusterID := d.Get("cluster_id").(string)

	if _, err := cfg.Client.Delete(ctx, client.ApiPath.KubernetesAccessKeyWithID(cfg.ProjectID, clusterID, d.Id()), nil); err != nil {
		return diag.FromErr(util.CheckDeleted(d, err, "Error deleting vnpaycloud_kubernetes_access_key"))
	}

	return nil
}

func expandNamespaces(v interface{}) []string {
	raw, _ := v.([]interface{})
	namespaces := make([]string, 0, len(raw))
	for _, ns := range raw {
		if s, ok := ns.(string); ok {
			namespaces = append(namespaces, s)
		}
	}
	return namespaces
}

func ttlDaysBetween(createdAt, expiresAt string) int {
	created, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		return 0
	}
	expires, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return 0
	}
	return int(math.Round(expires.Sub(created).Hours() / 24))
}
