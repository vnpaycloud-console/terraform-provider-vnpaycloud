package kubernetesaccesskey

import (
	"context"
	"net/http"
	"testing"

	"terraform-provider-vnpaycloud/vnpaycloud/dto"
	"terraform-provider-vnpaycloud/vnpaycloud/helper/client"
	"terraform-provider-vnpaycloud/vnpaycloud/helper/testhelpers"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestDataSourceKubernetesAccessKeysRead(t *testing.T) {
	for _, includeRevoked := range []bool{false, true} {
		var gotQuery string
		srv := testhelpers.NewMockServer(t, []testhelpers.Route{
			{
				Method:  "GET",
				Pattern: client.ApiPath.KubernetesAccessKeys(testhelpers.TestProjectID, "cluster-001"),
				Handler: func(w http.ResponseWriter, r *http.Request) {
					gotQuery = r.URL.Query().Get("include_revoked")
					testhelpers.JSONHandler(t, http.StatusOK, dto.ListKubernetesAccessKeysResponse{
						AccessKeys: []dto.KubernetesAccessKey{testAccessKey()},
					})(w, r)
				},
			},
		})
		cfg := testhelpers.NewMockConfig(t, srv.URL)

		ds := DataSourceKubernetesAccessKeys()
		d := schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{
			"cluster_id":      "cluster-001",
			"include_revoked": includeRevoked,
		})

		if diags := ds.ReadContext(context.Background(), d, cfg); diags.HasError() {
			t.Fatalf("unexpected error: %v", diags)
		}

		wantQuery := ""
		if includeRevoked {
			wantQuery = "true"
		}
		if gotQuery != wantQuery {
			t.Errorf("include_revoked=%v: query = %q, want %q", includeRevoked, gotQuery, wantQuery)
		}

		keys := d.Get("access_keys").([]interface{})
		if len(keys) != 1 {
			t.Fatalf("expected 1 access key, got %d", len(keys))
		}
		k := keys[0].(map[string]interface{})
		if k["name"] != "gitlab-ci" || k["role"] != "edit" || k["status"] != "active" {
			t.Errorf("unexpected access key: %v", k)
		}
		if ns := k["namespaces"].([]interface{}); len(ns) != 2 || ns[1] != "api" {
			t.Errorf("expected namespaces [app api], got %v", ns)
		}
	}
}
