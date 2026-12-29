package kubernetescluster

import (
	"context"
	"terraform-provider-vnpaycloud/vnpaycloud/config"
	"terraform-provider-vnpaycloud/vnpaycloud/dto"
	"terraform-provider-vnpaycloud/vnpaycloud/helper/client"
	"terraform-provider-vnpaycloud/vnpaycloud/util"
	"time"

	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func suppressForceNewOnImport(k, old, new string, d *schema.ResourceData) bool {
	return d.Id() != "" && (old == "" || old == "0")
}

func ResourceKubernetesCluster() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceClusterCreate,
		ReadContext:   resourceClusterRead,
		UpdateContext: resourceClusterUpdate,
		DeleteContext: resourceClusterDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(30 * time.Minute),
			Update: schema.DefaultTimeout(30 * time.Minute),
			Delete: schema.DefaultTimeout(15 * time.Minute),
		},
		Schema: map[string]*schema.Schema{
			// Cluster Information
			"name": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"k8s_version": {
				Type:     schema.TypeString,
				Optional: true,
				Computed: true,
			},
			"purpose": {
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},
			"private_gw_id": {
				Type:     schema.TypeString,
				Optional: true,
				ForceNew: true,
			},

			// Network Information
			"subnet_id": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"cni_plugin": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringInSlice([]string{"calico", "cilium"}, false),
			},
			"pod_cidr": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				ValidateFunc: validateCIDRPrefix(16, 18),
			},
			"service_cidr": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				ValidateFunc: validateCIDRPrefix(16, 20),
			},
			"api_server_fixed_ip": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				ValidateFunc: validation.IsIPv4Address,
			},

			// Master Information
			"cluster_size": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringInSlice([]string{"small", "medium", "large", "extra_large"}, false),
			},
			"control_plane_fixed_ips": {
				Type:     schema.TypeSet,
				Optional: true,
				Computed: true,
				ForceNew: true,
				Elem:     &schema.Schema{Type: schema.TypeString, ValidateFunc: validation.IsIPv4Address},
			},

			// Initial Worker Group (required for cluster creation)
			"default_worker_name": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				DiffSuppressFunc: suppressForceNewOnImport,
			},
			"default_worker_flavor": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				DiffSuppressFunc: suppressForceNewOnImport,
			},
			"default_worker_count": {
				Type:             schema.TypeInt,
				Optional:         true,
				ForceNew:         true,
				Default:          1,
				ValidateFunc:     validation.IntAtLeast(1),
				DiffSuppressFunc: suppressForceNewOnImport,
			},
			"default_worker_volume_type": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				DiffSuppressFunc: suppressForceNewOnImport,
			},
			"default_worker_volume_size": {
				Type:             schema.TypeInt,
				Optional:         true,
				ForceNew:         true,
				ValidateFunc:     validation.IntBetween(50, 200),
				DiffSuppressFunc: suppressForceNewOnImport,
			},
			"default_worker_ssh_key_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				DiffSuppressFunc: suppressForceNewOnImport,
			},
			"default_worker_fixed_ips": {
				Type:             schema.TypeList,
				Optional:         true,
				ForceNew:         true,
				Elem:             &schema.Schema{Type: schema.TypeString, ValidateFunc: validation.IsIPv4Address},
				DiffSuppressFunc: suppressForceNewOnImport,
			},

			// Computed attributes
			"zone": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"api_endpoint": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"private_ip": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"status": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"restore_status": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"access_mode": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"created_at": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"kubeconfig": {
				Type:      schema.TypeString,
				Computed:  true,
				Sensitive: true,
			},
		},
	}
}

func resourceClusterCreate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	cfg := meta.(*config.Config)

	createOpts := dto.CreateK8sClusterRequest{
		ClusterInformation: dto.K8sClusterInformation{
			Name: d.Get("name").(string),
		},
		NetworkInformation: dto.K8sNetworkInformation{
			SubnetID: d.Get("subnet_id").(string),
		},
		WorkerGroupInformation: dto.K8sWorkerGroupInformation{
			Flavor: d.Get("default_worker_flavor").(string),
		},
	}

	if v, ok := d.GetOk("k8s_version"); ok {
		createOpts.ClusterInformation.K8sVersion = v.(string)
	}
	if v, ok := d.GetOk("purpose"); ok {
		createOpts.ClusterInformation.Purpose = v.(string)
	}
	if v, ok := d.GetOk("private_gw_id"); ok {
		createOpts.ClusterInformation.PrivateGwID = v.(string)
	}
	if v, ok := d.GetOk("cni_plugin"); ok {
		createOpts.NetworkInformation.CniPlugin = v.(string)
	}
	if v, ok := d.GetOk("pod_cidr"); ok {
		createOpts.NetworkInformation.PodCidr = v.(string)
	}
	if v, ok := d.GetOk("service_cidr"); ok {
		createOpts.NetworkInformation.ServiceCidr = v.(string)
	}
	if v, ok := d.GetOk("cluster_size"); ok {
		createOpts.MasterInformation.ClusterSize = v.(string)
	}
	if v, ok := d.GetOk("api_server_fixed_ip"); ok {
		createOpts.NetworkInformation.ApiServerFixedIP = v.(string)
	}
	if v, ok := d.GetOk("control_plane_fixed_ips"); ok {
		createOpts.MasterInformation.ControlPlaneFixedIPs = util.ExpandIPSet(v)
	}
	if v, ok := d.GetOk("default_worker_fixed_ips"); ok {
		createOpts.WorkerGroupInformation.FixedIPs = util.ExpandStringList(v)
	}
	if v, ok := d.GetOk("default_worker_name"); ok {
		createOpts.WorkerGroupInformation.Name = v.(string)
	}
	if v, ok := d.GetOk("default_worker_count"); ok {
		createOpts.WorkerGroupInformation.NumWorkers = v.(int)
	}
	if v, ok := d.GetOk("default_worker_volume_type"); ok {
		createOpts.WorkerGroupInformation.VolumeType = v.(string)
	}
	if v, ok := d.GetOk("default_worker_volume_size"); ok {
		createOpts.WorkerGroupInformation.VolumeSize = v.(int)
	}
	if v, ok := d.GetOk("default_worker_ssh_key_id"); ok {
		createOpts.WorkerGroupInformation.SshKeyID = v.(string)
	}

	tflog.Debug(ctx, "vnpaycloud_kubernetes_cluster create options", map[string]interface{}{"create_opts": createOpts})

	createResp := &dto.K8sClusterResponse{}
	_, err := cfg.Client.Post(ctx, client.ApiPath.Clusters(cfg.ProjectID), createOpts, createResp, nil)
	if err != nil {
		return diag.Errorf("Error creating vnpaycloud_kubernetes_cluster: %s", err)
	}

	d.SetId(createResp.Cluster.ID)

	stateConf := &retry.StateChangeConf{
		Pending:    []string{"creating", "initiating", "pending_create", "unknown"},
		Target:     []string{"active"},
		Refresh:    clusterStateRefreshFunc(ctx, cfg.Client, cfg.ProjectID, createResp.Cluster.ID),
		Timeout:    d.Timeout(schema.TimeoutCreate),
		Delay:      30 * time.Second,
		MinTimeout: 15 * time.Second,
	}

	_, err = stateConf.WaitForStateContext(ctx)
	if err != nil {
		return diag.Errorf("Error waiting for vnpaycloud_kubernetes_cluster %s to become ready: %s", createResp.Cluster.ID, err)
	}

	return resourceClusterRead(ctx, d, meta)
}

func resourceClusterRead(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	cfg := meta.(*config.Config)

	resp := &dto.K8sClusterResponse{}
	_, err := cfg.Client.Get(ctx, client.ApiPath.ClusterWithID(cfg.ProjectID, d.Id()), resp, nil)
	if err != nil {
		return diag.FromErr(util.CheckNotFound(d, err, "Error retrieving vnpaycloud_kubernetes_cluster"))
	}

	tflog.Debug(ctx, "Retrieved vnpaycloud_kubernetes_cluster "+d.Id(), map[string]interface{}{"cluster": resp.Cluster})

	d.Set("name", resp.Cluster.Name)
	d.Set("k8s_version", resp.Cluster.K8sVersion)
	d.Set("purpose", resp.Cluster.Purpose)
	d.Set("private_gw_id", resp.Cluster.PrivateGwID)
	if resp.Cluster.SubnetID != "" {
		d.Set("subnet_id", resp.Cluster.SubnetID)
	}
	d.Set("cni_plugin", resp.Cluster.CniPlugin)
	d.Set("pod_cidr", resp.Cluster.PodCidr)
	d.Set("service_cidr", resp.Cluster.ServiceCidr)
	d.Set("cluster_size", resp.Cluster.ClusterSize)
	d.Set("api_server_fixed_ip", resp.Cluster.ApiServerFixedIP)
	d.Set("control_plane_fixed_ips", resp.Cluster.ControlPlaneFixedIPs)
	d.Set("zone", resp.Cluster.Zone)
	d.Set("api_endpoint", resp.Cluster.ApiEndpoint)
	d.Set("private_ip", resp.Cluster.PrivateIP)
	d.Set("status", resp.Cluster.Status)
	d.Set("restore_status", resp.Cluster.RestoreStatus)
	d.Set("access_mode", resp.Cluster.AccessMode)
	d.Set("created_at", resp.Cluster.CreatedAt)

	// Fetch kubeconfig if cluster is active.
	if resp.Cluster.Status == "active" {
		kcResp := &dto.KubeconfigResponse{}
		_, err := cfg.Client.Get(ctx, client.ApiPath.ClusterKubeconfig(cfg.ProjectID, d.Id()), kcResp, nil)
		if err != nil {
			tflog.Warn(ctx, "Failed to fetch kubeconfig for cluster "+d.Id(), map[string]interface{}{"error": err})
		} else {
			d.Set("kubeconfig", kcResp.Kubeconfig)
		}
	}

	return nil
}

func resourceClusterUpdate(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	if diags := resourceClusterUpdateInner(ctx, d, meta); diags.HasError() {
		return append(resourceClusterRead(ctx, d, meta), diags...)
	} else {
		return diags
	}
}

func resourceClusterUpdateInner(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	cfg := meta.(*config.Config)

	if d.HasChange("k8s_version") {
		upgradeOpts := dto.UpgradeClusterVersionRequest{
			K8sVersion: d.Get("k8s_version").(string),
		}
		tflog.Debug(ctx, "vnpaycloud_kubernetes_cluster upgrade version", map[string]interface{}{"opts": upgradeOpts})

		if _, err := cfg.Client.Post(ctx, client.ApiPath.ClusterUpgradeVersion(cfg.ProjectID, d.Id()), upgradeOpts, &dto.K8sClusterResponse{}, nil); err != nil {
			return diag.Errorf("Error upgrading vnpaycloud_kubernetes_cluster %s version: %s", d.Id(), err)
		}
		if err := waitClusterActive(ctx, cfg, d); err != nil {
			return diag.Errorf("Error waiting for vnpaycloud_kubernetes_cluster %s to finish upgrading: %s", d.Id(), err)
		}
	}

	if d.HasChange("cluster_size") {
		sizeOpts := dto.ChangeClusterSizeRequest{
			ClusterSize: d.Get("cluster_size").(string),
		}
		tflog.Debug(ctx, "vnpaycloud_kubernetes_cluster change size", map[string]interface{}{"opts": sizeOpts})

		if _, err := cfg.Client.Post(ctx, client.ApiPath.ClusterChangeSize(cfg.ProjectID, d.Id()), sizeOpts, &dto.K8sClusterResponse{}, nil); err != nil {
			return diag.Errorf("Error changing vnpaycloud_kubernetes_cluster %s size: %s", d.Id(), err)
		}
		if err := waitClusterActive(ctx, cfg, d); err != nil {
			return diag.Errorf("Error waiting for vnpaycloud_kubernetes_cluster %s to finish resizing: %s", d.Id(), err)
		}
	}

	return resourceClusterRead(ctx, d, meta)
}

func waitClusterActive(ctx context.Context, cfg *config.Config, d *schema.ResourceData) error {
	return WaitClusterActive(ctx, cfg.Client, cfg.ProjectID, d.Id(), d.Timeout(schema.TimeoutUpdate))
}

func resourceClusterDelete(ctx context.Context, d *schema.ResourceData, meta interface{}) diag.Diagnostics {
	cfg := meta.(*config.Config)

	resp := &dto.K8sClusterResponse{}
	if _, err := cfg.Client.Get(ctx, client.ApiPath.ClusterWithID(cfg.ProjectID, d.Id()), resp, nil); err != nil {
		return diag.FromErr(util.CheckDeleted(d, err, "Error retrieving vnpaycloud_kubernetes_cluster"))
	}

	if resp.Cluster.Status != "deleting" {
		if _, err := cfg.Client.Delete(ctx, client.ApiPath.ClusterWithID(cfg.ProjectID, d.Id()), nil); err != nil {
			return diag.FromErr(util.CheckDeleted(d, err, "Error deleting vnpaycloud_kubernetes_cluster"))
		}
	}

	stateConf := &retry.StateChangeConf{
		Pending:    []string{"deleting", "active", "error", "failed", "unknown"},
		Target:     []string{"deleted"},
		Refresh:    clusterStateRefreshFunc(ctx, cfg.Client, cfg.ProjectID, d.Id()),
		Timeout:    d.Timeout(schema.TimeoutDelete),
		Delay:      15 * time.Second,
		MinTimeout: 10 * time.Second,
	}

	_, err := stateConf.WaitForStateContext(ctx)
	if err != nil {
		return diag.Errorf("Error waiting for vnpaycloud_kubernetes_cluster %s to delete: %s", d.Id(), err)
	}

	return nil
}
