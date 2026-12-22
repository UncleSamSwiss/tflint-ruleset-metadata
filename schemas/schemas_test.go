package schemas_test

import (
	"testing"

	"github.com/UncleSamSwiss/tflint-ruleset-metadata/schemas"
)

func set(types []string) map[string]bool {
	m := make(map[string]bool, len(types))
	for _, t := range types {
		m[t] = true
	}
	return m
}

func TestAzurermTagsLeavesOutTypesWithoutTags(t *testing.T) {
	got := set(schemas.AzurermTags())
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

func TestAzurermTagsContainsTypesWithTags(t *testing.T) {
	got := set(schemas.AzurermTags())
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
