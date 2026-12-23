package resources

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// splitImportID splits a composite import ID in the format "parent_id/child_id"
// and returns [parent_id, child_id].  Returns nil when the format is invalid
// (empty segments or missing separator).
func splitImportID(id string) []string {
	parts := strings.SplitN(id, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil
	}
	return parts
}

// readString is what Read stores for an optional string the backend answers "" for when it is not set: "" keeps a
// prior null or "" (null stays null, an explicit "" stays ""; unknown becomes null), while a real prior value the
// backend cleared becomes "" so the plan shows the drift. Older provider versions stored "" for a null configuration;
// that converges with one in-place apply, and replaceIfValueChanged keeps it from replacing the object.
func readString(prior types.String, remote string) types.String {
	if remote == "" && (prior.IsNull() || prior.IsUnknown()) {
		return types.StringNull()
	}
	return types.StringValue(remote)
}

// keepIfEmpty is for values stored during apply that the response may leave empty (computed attributes, defaults the
// backend fills in): the planned value is kept then, and an unknown one becomes null (it must be known after apply).
func keepIfEmpty(plan types.String, remote string) types.String {
	if remote != "" {
		return types.StringValue(remote)
	}
	if plan.IsUnknown() {
		return types.StringNull()
	}
	return plan
}

// readDefaulted is readString for an attribute the backend fills with def when it is not set: def read back for a
// configured "" is still that "".
func readDefaulted(prior types.String, remote, def string) types.String {
	if isEmptyDefault(prior, remote, def) {
		return prior
	}
	return readString(prior, remote)
}

// applyDefaulted is keepIfEmpty with readDefaulted's rule for a configured "".
func applyDefaulted(plan types.String, remote, def string) types.String {
	if isEmptyDefault(plan, remote, def) {
		return plan
	}
	return keepIfEmpty(plan, remote)
}

func isEmptyDefault(v types.String, remote, def string) bool {
	return remote == def && !v.IsNull() && !v.IsUnknown() && v.ValueString() == ""
}

// readBool keeps an unset optional bool null when the backend answers its zero value.
func readBool(prior types.Bool, remote bool) types.Bool {
	if !remote && prior.IsNull() {
		return prior
	}
	return types.BoolValue(remote)
}

// replaceIfValueChanged forces replacement when a string changes, but not between null and "" (the backend stores both
// as "", and older provider versions stored "" for null).
var replaceIfValueChanged = []planmodifier.String{stringplanmodifier.RequiresReplaceIf(
	func(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
		resp.RequiresReplace = req.PlanValue.IsUnknown() || req.PlanValue.ValueString() != req.StateValue.ValueString()
	}, "Replace when the value changes (null and \"\" are the same value).", "Replace when the value changes (null and `\"\"` are the same value).")}
