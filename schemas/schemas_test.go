package schemas_test

import (
	"strings"
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/schemas"
)

func TestTypesPanicsForAnUnknownList(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error(`Types("no_such_list") did not panic`)
		}
	}()
	schemas.Types("no_such_list")
}

func set(types []string) map[string]bool {
	m := make(map[string]bool, len(types))
	for _, t := range types {
		m[t] = true
	}
	return m
}

func TestAzurermTagsLeavesOutTypesWithoutTags(t *testing.T) {
	got := set(schemas.Types(schemas.AzurermTags))
	for _, typ := range []string{
		"azurerm_role_assignment",
		"azurerm_role_definition",
		"azurerm_federated_identity_credential",
		"azurerm_storage_container",
		"azurerm_storage_blob",
		"azurerm_storage_account_network_rules",
		"azurerm_storage_management_policy",
		"azurerm_storage_container_immutability_policy",
	} {
		if got[typ] {
			t.Errorf("%s has no tags but is a Supported Type", typ)
		}
	}
}

func kubernetesLists() map[string][]string {
	return map[string][]string{
		"annotations": schemas.Types(schemas.KubernetesAnnotations),
		"labels":      schemas.Types(schemas.KubernetesLabels),
	}
}

func TestKubernetesListsLeaveOutTypesThatManageOrCarryNoMetadata(t *testing.T) {
	for name, list := range kubernetesLists() {
		got := set(list)
		// kubernetes_labels / kubernetes_annotations manage metadata on other objects;
		// the *_data types patch data into existing objects. Their metadata block has
		// neither annotations nor labels, so the schema-derived lists leave them out
		// without any hard-coded skip.
		for _, typ := range []string{"kubernetes_labels", "kubernetes_annotations", "kubernetes_config_map_v1_data"} {
			if got[typ] {
				t.Errorf("%s: %s is a Supported Type", name, typ)
			}
		}
		for _, typ := range list {
			if strings.HasSuffix(typ, "_data") {
				t.Errorf("%s: %s is a Supported Type", name, typ)
			}
		}
	}
}

func TestKubernetesListsContainTypesWithMetadataAndKubernetesManifest(t *testing.T) {
	for name, list := range kubernetesLists() {
		got := set(list)
		for _, typ := range []string{
			"kubernetes_manifest",
			"kubernetes_namespace_v1",
			"kubernetes_config_map_v1",
			"kubernetes_deployment_v1",
			"kubernetes_service_v1",
			"kubernetes_secret_v1",
		} {
			if !got[typ] {
				t.Errorf("%s: %s is not a Supported Type", name, typ)
			}
		}
	}
}

func TestAzapiTagsIsAzapiResourceOnly(t *testing.T) {
	if got := schemas.Types(schemas.AzapiTags); len(got) != 1 || got[0] != "azapi_resource" {
		t.Errorf("want only azapi_resource, got %v", got)
	}
}

func TestAzapiARMTypesAreLowercaseTypesWithAnAPIVersion(t *testing.T) {
	for _, name := range []string{schemas.AzapiARMTypes, schemas.AzapiARMNewest} {
		for _, armType := range schemas.Types(name) {
			typ, apiVersion, ok := strings.Cut(armType, "@")
			if !ok || typ == "" || apiVersion == "" || strings.ToLower(armType) != armType {
				t.Errorf("%s: %q is not a lowercase namespace/type@api-version", name, armType)
			}
		}
	}
}

func TestAwsTagsContainsTypesWithATagsMapOnly(t *testing.T) {
	got := set(schemas.Types(schemas.AwsTags))
	for _, typ := range []string{"aws_s3_bucket", "aws_instance", "aws_vpc", "aws_iam_role", "aws_lambda_function"} {
		if !got[typ] {
			t.Errorf("%s has a tags map but is not a Supported Type", typ)
		}
	}
	// aws_autoscaling_group has `tag {}` blocks, aws_devopsguru_resource_collection a
	// `tags` block; the others carry no tags.
	for _, typ := range []string{"aws_autoscaling_group", "aws_autoscaling_group_tag", "aws_devopsguru_resource_collection", "aws_iam_role_policy_attachment", "aws_s3_bucket_policy"} {
		if got[typ] {
			t.Errorf("%s has no tags map but is a Supported Type", typ)
		}
	}
}

func TestGoogleLabelsIsTheUnionOfGoogleAndGoogleBeta(t *testing.T) {
	got := set(schemas.Types(schemas.GoogleLabels))
	defaults := set(schemas.Types(schemas.GoogleLabelsDefaults))
	// google_api_gateway_api is google-beta only.
	for _, typ := range []string{"google_storage_bucket", "google_compute_instance", "google_api_gateway_api", "google_cloud_identity_group"} {
		if !got[typ] {
			t.Errorf("%s has a labels map but is not a Supported Type", typ)
		}
	}
	// google_deployment_manager_deployment has a `labels` block.
	for _, typ := range []string{"google_deployment_manager_deployment", "google_project_iam_member"} {
		if got[typ] {
			t.Errorf("%s has no labels map but is a Supported Type", typ)
		}
	}
	if !defaults["google_storage_bucket"] || !defaults["google_api_gateway_api"] {
		t.Error("types with effective_labels must receive Provider Defaults")
	}
	// No effective_labels.
	if defaults["google_cloud_identity_group"] {
		t.Error("google_cloud_identity_group must not receive Provider Defaults")
	}
}

func TestAzurermTagsContainsTypesWithTags(t *testing.T) {
	got := set(schemas.Types(schemas.AzurermTags))
	for _, typ := range []string{
		"azurerm_resource_group",
		"azurerm_storage_account",
		"azurerm_key_vault",
		"azurerm_kubernetes_cluster",
		"azurerm_linux_virtual_machine",
		"azurerm_user_assigned_identity",
	} {
		if !got[typ] {
			t.Errorf("%s has tags but is not a Supported Type", typ)
		}
	}
}

func TestCompareAPIVersionsOrdersByDateThenStableAfterSuffixes(t *testing.T) {
	// Oldest to newest.
	ordered := []string{
		"2023-12-31",
		"2024-10-01-beta",
		"2024-10-01-preview",
		"2024-10-01",
		"2024-10-02-preview",
		"2024-10-02",
	}
	for i, a := range ordered {
		for j, b := range ordered {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := schemas.CompareAPIVersions(a, b); got != want {
				t.Errorf("CompareAPIVersions(%q, %q) = %d, want %d", a, b, got, want)
			}
		}
	}
}

func TestSetHoldsTheEntriesOfAList(t *testing.T) {
	set := schemas.Set(schemas.AzapiTags)
	if len(set) != 1 || !set["azapi_resource"] {
		t.Fatalf("want {azapi_resource}, got %v", set)
	}
}
