package kubernetesaccesskey

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"terraform-provider-vnpaycloud/vnpaycloud/dto"
	"terraform-provider-vnpaycloud/vnpaycloud/helper/client"
	"terraform-provider-vnpaycloud/vnpaycloud/helper/testhelpers"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const testKubeconfig = "apiVersion: v1\nkind: Config\n"

func testAccessKey() dto.KubernetesAccessKey {
	return dto.KubernetesAccessKey{
		ID:                   "ak-001",
		ClusterID:            "cluster-001",
		Name:                 "gitlab-ci",
		Role:                 "edit",
		Namespaces:           []string{"app", "api"},
		IsClusterRoleBinding: false,
		ExpiresAt:            "2027-03-01T00:00:00Z",
		Status:               "active",
		CreatedAt:            "2026-12-01T00:00:00Z",
	}
}

func TestResourceKubernetesAccessKeySchema(t *testing.T) {
	res := ResourceKubernetesAccessKey()

	for _, key := range []string{"cluster_id", "name", "role"} {
		if !res.Schema[key].Required || !res.Schema[key].ForceNew {
			t.Errorf("expected %s to be Required+ForceNew", key)
		}
	}
	for _, key := range []string{"namespaces", "ttl_days", "is_private_access"} {
		if !res.Schema[key].Optional || !res.Schema[key].ForceNew {
			t.Errorf("expected %s to be Optional+ForceNew", key)
		}
	}
	for _, key := range []string{"kubeconfig", "kubeconfig_b64"} {
		if !res.Schema[key].Sensitive {
			t.Errorf("expected %s to be Sensitive", key)
		}
	}
	if res.UpdateContext != nil {
		t.Error("expected no UpdateContext, every attribute is ForceNew")
	}
	if err := res.InternalValidate(nil, true); err != nil {
		t.Fatalf("schema is invalid: %v", err)
	}
}

func TestResourceKubernetesAccessKeyCreate(t *testing.T) {
	key := testAccessKey()
	var gotBody dto.CreateKubernetesAccessKeyRequest

	srv := testhelpers.NewMockServer(t, []testhelpers.Route{
		{
			Method:  "POST",
			Pattern: client.ApiPath.KubernetesAccessKeys(testhelpers.TestProjectID, "cluster-001"),
			Handler: func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Errorf("decode body: %v", err)
				}
				testhelpers.JSONHandler(t, http.StatusOK, dto.KubernetesAccessKeyResponse{
					AccessKey:     key,
					KubeconfigB64: base64.StdEncoding.EncodeToString([]byte(testKubeconfig)),
				})(w, r)
			},
		},
		{
			Method:  "GET",
			Pattern: client.ApiPath.KubernetesAccessKeyWithID(testhelpers.TestProjectID, "cluster-001", "ak-001"),
			Handler: testhelpers.JSONHandler(t, http.StatusOK, dto.KubernetesAccessKeyResponse{AccessKey: key}),
		},
	})
	cfg := testhelpers.NewMockConfig(t, srv.URL)

	res := ResourceKubernetesAccessKey()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{
		"cluster_id": "cluster-001",
		"name":       "gitlab-ci",
		"role":       "edit",
		"namespaces": []interface{}{"app", "api"},
	})

	if diags := res.CreateContext(context.Background(), d, cfg); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	want := dto.CreateKubernetesAccessKeyRequest{Name: "gitlab-ci", Role: "edit", Namespaces: []string{"app", "api"}, TTLDays: 90}
	if !reflect.DeepEqual(gotBody, want) {
		t.Errorf("request body = %+v, want %+v", gotBody, want)
	}
	if d.Id() != "ak-001" {
		t.Errorf("expected id ak-001, got %s", d.Id())
	}
	if v := d.Get("kubeconfig").(string); v != testKubeconfig {
		t.Errorf("expected decoded kubeconfig, got %q", v)
	}
	if v := d.Get("kubeconfig_b64").(string); v == "" {
		t.Error("expected kubeconfig_b64 to be set")
	}
	if v := d.Get("status").(string); v != "active" {
		t.Errorf("expected status active, got %s", v)
	}
}

func TestResourceKubernetesAccessKeyReadKeepsKubeconfig(t *testing.T) {
	key := testAccessKey()
	srv := testhelpers.NewMockServer(t, []testhelpers.Route{
		{
			Method:  "GET",
			Pattern: client.ApiPath.KubernetesAccessKeyWithID(testhelpers.TestProjectID, "cluster-001", "ak-001"),
			Handler: testhelpers.JSONHandler(t, http.StatusOK, dto.KubernetesAccessKeyResponse{AccessKey: key}),
		},
	})
	cfg := testhelpers.NewMockConfig(t, srv.URL)

	res := ResourceKubernetesAccessKey()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{
		"cluster_id": "cluster-001",
		"kubeconfig": testKubeconfig,
	})
	d.SetId("ak-001")

	if diags := res.ReadContext(context.Background(), d, cfg); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if v := d.Get("kubeconfig").(string); v != testKubeconfig {
		t.Errorf("read must not clear kubeconfig, got %q", v)
	}
	if v := d.Get("namespaces").([]interface{}); len(v) != 2 || v[0] != "app" {
		t.Errorf("expected namespaces [app api], got %v", v)
	}
}

func TestResourceKubernetesAccessKeyReadNotFound(t *testing.T) {
	srv := testhelpers.NewMockServer(t, []testhelpers.Route{
		{
			Method:  "GET",
			Pattern: client.ApiPath.KubernetesAccessKeyWithID(testhelpers.TestProjectID, "cluster-001", "ak-001"),
			Handler: testhelpers.EmptyHandler(http.StatusNotFound),
		},
	})
	cfg := testhelpers.NewMockConfig(t, srv.URL)

	res := ResourceKubernetesAccessKey()
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"cluster_id": "cluster-001"})
	d.SetId("ak-001")

	if diags := res.ReadContext(context.Background(), d, cfg); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if d.Id() != "" {
		t.Errorf("expected revoked/missing key to be removed from state, id = %s", d.Id())
	}
}

func TestResourceKubernetesAccessKeyDelete(t *testing.T) {
	for _, code := range []int{http.StatusOK, http.StatusNotFound} {
		srv := testhelpers.NewMockServer(t, []testhelpers.Route{
			{
				Method:  "DELETE",
				Pattern: client.ApiPath.KubernetesAccessKeyWithID(testhelpers.TestProjectID, "cluster-001", "ak-001"),
				Handler: testhelpers.EmptyHandler(code),
			},
		})
		cfg := testhelpers.NewMockConfig(t, srv.URL)

		res := ResourceKubernetesAccessKey()
		d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"cluster_id": "cluster-001"})
		d.SetId("ak-001")

		if diags := res.DeleteContext(context.Background(), d, cfg); diags.HasError() {
			t.Fatalf("status %d: unexpected error: %v", code, diags)
		}
	}
}

func TestResourceKubernetesAccessKeyImport(t *testing.T) {
	res := ResourceKubernetesAccessKey()

	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{})
	d.SetId("cluster-001/ak-001")
	out, err := res.Importer.StateContext(context.Background(), d, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out[0].Id() != "ak-001" || out[0].Get("cluster_id").(string) != "cluster-001" {
		t.Errorf("unexpected import result id=%s cluster_id=%s", out[0].Id(), out[0].Get("cluster_id"))
	}

	bad := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{})
	bad.SetId("ak-001")
	if _, err := res.Importer.StateContext(context.Background(), bad, nil); err == nil {
		t.Error("expected error for import id without cluster_id")
	}
}

func TestResourceKubernetesAccessKeyReadAfterImport(t *testing.T) {
	key := testAccessKey()
	key.Namespaces = nil
	srv := testhelpers.NewMockServer(t, []testhelpers.Route{
		{
			Method:  "GET",
			Pattern: client.ApiPath.KubernetesAccessKeyWithID(testhelpers.TestProjectID, "cluster-001", "ak-001"),
			Handler: testhelpers.JSONHandler(t, http.StatusOK, dto.KubernetesAccessKeyResponse{AccessKey: key}),
		},
	})
	cfg := testhelpers.NewMockConfig(t, srv.URL)

	res := ResourceKubernetesAccessKey()
	d := res.Data(&terraform.InstanceState{ID: "cluster-001/ak-001", Attributes: map[string]string{}})
	out, err := res.Importer.StateContext(context.Background(), d, cfg)
	if err != nil {
		t.Fatalf("unexpected import error: %v", err)
	}
	d = out[0]
	if diags := res.ReadContext(context.Background(), d, cfg); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	if v := d.Get("ttl_days").(int); v != 90 {
		t.Errorf("expected ttl_days 90 derived from created_at/expires_at, got %d", v)
	}
	if v, ok := d.GetOk("is_private_access"); ok && v.(bool) {
		t.Errorf("expected is_private_access false after import, got %v", v)
	}
	if v := d.Get("namespaces").([]interface{}); len(v) != 0 {
		t.Errorf("expected no namespaces, got %v", v)
	}
	if v := d.Get("kubeconfig").(string); v != "" {
		t.Errorf("expected no kubeconfig after import, got %q", v)
	}
}

func TestTTLDaysBetween(t *testing.T) {
	cases := []struct {
		created, expires string
		want             int
	}{
		{"2026-12-17T09:11:34Z", "2027-03-17T09:11:34Z", 90},
		{"2026-12-17T09:11:34Z", "2027-01-16T09:11:34Z", 30},
		{"2026-12-17T09:11:34Z", "2027-06-15T09:11:35Z", 180},
		{"", "2027-03-17T09:11:34Z", 0},
		{"2026-12-17T09:11:34Z", "bad", 0},
	}
	for _, c := range cases {
		if got := ttlDaysBetween(c.created, c.expires); got != c.want {
			t.Errorf("ttlDaysBetween(%q, %q) = %d, want %d", c.created, c.expires, got, c.want)
		}
	}
}

func TestValidateRoleNamespaces(t *testing.T) {
	cases := []struct {
		role    string
		count   int
		wantErr bool
	}{
		{"cluster-admin", 0, false},
		{"cluster-admin", 1, true},
		{"admin", 0, true},
		{"admin", 1, false},
		{"edit", 0, true},
		{"edit", 2, false},
		{"view", 0, false},
		{"view", 1, false},
	}
	for _, c := range cases {
		err := validateRoleNamespaces(c.role, c.count)
		if (err != nil) != c.wantErr {
			t.Errorf("validateRoleNamespaces(%q, %d) err = %v, wantErr %v", c.role, c.count, err, c.wantErr)
		}
	}
}
