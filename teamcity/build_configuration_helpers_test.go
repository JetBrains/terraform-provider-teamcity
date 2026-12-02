package teamcity

import (
	"testing"

	"terraform-provider-teamcity/models"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func stringMap(t *testing.T, values map[string]string) types.Map {
	t.Helper()
	elements := make(map[string]attr.Value, len(values))
	for k, v := range values {
		elements[k] = types.StringValue(v)
	}
	return types.MapValueMust(types.StringType, elements)
}

func serverProps(values map[string]string) *models.Properties {
	props := &models.Properties{}
	for k, v := range values {
		props.Property = append(props.Property, models.Property{Name: k, Value: v})
	}
	return props
}

func mergeToStrings(t *testing.T, actual *models.Properties, current types.Map) map[string]string {
	t.Helper()
	var diags diag.Diagnostics
	merged := mergePropertiesFromServer(actual, current, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	out := map[string]string{}
	for k, v := range merged.Elements() {
		out[k] = v.(types.String).ValueString()
	}
	return out
}

func TestMergePropertiesFromServer_keepsSecureValueTeamCityBlanks(t *testing.T) {
	plan := stringMap(t, map[string]string{"secure:github_access_token": "%PAT%", "guthub_repo": "repo"})
	got := mergeToStrings(t, serverProps(map[string]string{"secure:github_access_token": "", "guthub_repo": "repo"}), plan)
	if got["secure:github_access_token"] != "%PAT%" || got["guthub_repo"] != "repo" {
		t.Fatalf("secure value was not preserved: %v", got)
	}
}

func TestMergePropertiesFromServer_keepsSecureValueTeamCityOmits(t *testing.T) {
	plan := stringMap(t, map[string]string{"secure:github_access_token": "%PAT%", "guthub_repo": "repo"})
	got := mergeToStrings(t, serverProps(map[string]string{"guthub_repo": "repo"}), plan)
	if got["secure:github_access_token"] != "%PAT%" {
		t.Fatalf("omitted secure value was not preserved: %v", got)
	}
}

func TestMergePropertiesFromServer_keepsSecureValueWhenOnlySecurePropertiesExist(t *testing.T) {
	plan := stringMap(t, map[string]string{"secure:token": "%PAT%"})
	got := mergeToStrings(t, nil, plan)
	if len(got) != 1 || got["secure:token"] != "%PAT%" {
		t.Fatalf("secure value was not preserved: %v", got)
	}
}

func TestMergePropertiesFromServer_serverValueWinsForOrdinaryAndNonEmptySecure(t *testing.T) {
	plan := stringMap(t, map[string]string{"a": "old", "secure:x": "old"})
	got := mergeToStrings(t, serverProps(map[string]string{"a": "new", "secure:x": "new"}), plan)
	if got["a"] != "new" || got["secure:x"] != "new" {
		t.Fatalf("server values should win: %v", got)
	}
}

func TestMergePropertiesFromServer_importHasNothingToPreserve(t *testing.T) {
	got := mergeToStrings(t, serverProps(map[string]string{"secure:x": ""}), types.MapNull(types.StringType))
	if v, ok := got["secure:x"]; !ok || v != "" {
		t.Fatalf("expected the empty server value on import: %v", got)
	}
}

func TestMergePropertiesFromServer_emptyShapeIsUnchanged(t *testing.T) {
	var diags diag.Diagnostics
	if m := mergePropertiesFromServer(nil, types.MapNull(types.StringType), &diags); !m.IsNull() {
		t.Fatal("null current should stay null")
	}
	if m := mergePropertiesFromServer(nil, stringMap(t, map[string]string{}), &diags); m.IsNull() || len(m.Elements()) != 0 {
		t.Fatal("empty current should stay empty")
	}
}
