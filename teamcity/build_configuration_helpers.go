package teamcity

import (
	"strings"
	"terraform-provider-teamcity/models"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// mergePropertiesFromServer maps a TeamCity properties payload into a Terraform
// state value while preserving the user-intended shape of an absent map.
//
// When the server returns no properties, we cannot blindly write MapNull: if the
// user wrote `properties = {}` in HCL, the prior state holds a non-null empty
// map, and replacing it with MapNull produces a perpetual `+ properties = {}`
// plan diff (null != empty in Terraform's diff engine). Conversely, if the user
// omitted `properties` entirely the prior state is null and we keep it that way.
//
// Secure properties ("secure:*") are never returned by TeamCity, so the value already in
// current (the plan or prior state) is kept for them.
//
// Used by build_configuration_feature, _step, and _trigger resources, which all
// expose a generic Optional+Computed `properties` map attribute.
func mergePropertiesFromServer(actual *models.Properties, current types.Map, diags *diag.Diagnostics) types.Map {
	// TeamCity never returns the value of a secure property (the name starts with
	// "secure:"): it comes back empty or not at all. Taking that at face value makes
	// Terraform fail every create/update with "Provider produced inconsistent result
	// after apply" (planned "%TOKEN%", now ""). Keep the value we already hold for
	// those properties; TeamCity cannot tell us a different one.
	preserved := preservedSecureProperties(current)

	if actual == nil || len(actual.Property) == 0 {
		if len(preserved) > 0 {
			props, d := types.MapValue(types.StringType, preserved)
			diags.Append(d...)
			if !d.HasError() {
				return props
			}
		}
		if current.IsNull() || current.IsUnknown() {
			return types.MapNull(types.StringType)
		}
		return types.MapValueMust(types.StringType, map[string]attr.Value{})
	}

	propsMap := make(map[string]attr.Value, len(actual.Property))
	for _, p := range actual.Property {
		propsMap[p.Name] = types.StringValue(p.Value)
	}
	for name, value := range preserved {
		if server, ok := propsMap[name]; !ok || server.(types.String).ValueString() == "" {
			propsMap[name] = value
		}
	}
	props, d := types.MapValue(types.StringType, propsMap)
	diags.Append(d...)
	if d.HasError() {
		return current
	}
	return props
}

// secureProperty reports whether TeamCity hides the value of a property with this name.
func secureProperty(name string) bool {
	return strings.HasPrefix(name, "secure:")
}

// preservedSecureProperties returns the known, non-empty secure properties held in current.
func preservedSecureProperties(current types.Map) map[string]attr.Value {
	preserved := map[string]attr.Value{}
	if current.IsNull() || current.IsUnknown() {
		return preserved
	}
	for name, value := range current.Elements() {
		str, ok := value.(types.String)
		if secureProperty(name) && ok && !str.IsNull() && !str.IsUnknown() && str.ValueString() != "" {
			preserved[name] = value
		}
	}
	return preserved
}
