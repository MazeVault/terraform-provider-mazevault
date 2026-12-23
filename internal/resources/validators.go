package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// postActionOnFailureValues is the on_failure vocabulary every post-rotation action (secret, certificate,
// Entra) accepts on the backend: abort stops the remaining actions and marks the execution for operator
// attention, warn logs and continues, continue (the default) continues.
var postActionOnFailureValues = []string{"abort", "warn", "continue"}

// postActionOnFailureDescription documents the on_failure attribute of a post-rotation action.
const postActionOnFailureDescription = "Behaviour when this action fails after its retries: `abort` (stop the remaining actions and mark the " +
	"execution for operator attention), `warn` (log and continue) or `continue` (the default). Other values are rejected at plan time."

// entraOnFailureDescription is postActionOnFailureDescription for an Entra credential, whose post-rotation actions
// deliver the new secret: an aborting failure rolls the whole rotation back.
const entraOnFailureDescription = "Behaviour when this action fails after its retries: `abort` stops the remaining actions and rolls the " +
	"rotation back (the targets written so far are restored, the new secret is removed from Entra ID unless a target could not be " +
	"restored, the current credential stays in use and the rotation fails and is retried), `warn` or `continue` run the remaining actions and keep the new secret, " +
	"but the rotation needs an operator (a staged secondary is not promoted until it is verified). The rollback restores a Key Vault secret, " +
	"a Kubernetes secret and an agent file and repeats a Spring refresh or IIS recycle that already ran. When omitted, a new action that delivers " +
	"the secret (`azure_keyvault`, `kubernetes_secret`, `agent_secret_sync`) gets `abort`, any other new action `continue`, and an action " +
	"that already exists keeps its value. Other values are rejected at plan time."

// oneOfStringValidator rejects a String attribute value outside a fixed set at plan time,
// mirroring a backend allowlist. Null/unknown values pass.
type oneOfStringValidator struct{ values []string }

// OneOfString returns a validator that ensures a String attribute is one of values.
func OneOfString(values ...string) validator.String { return oneOfStringValidator{values: values} }

func (v oneOfStringValidator) Description(_ context.Context) string {
	return "value must be one of: " + strings.Join(v.values, ", ")
}

func (v oneOfStringValidator) MarkdownDescription(_ context.Context) string {
	return "value must be one of: `" + strings.Join(v.values, "`, `") + "`"
}

func (v oneOfStringValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if value := req.ConfigValue.ValueString(); !slices.Contains(v.values, value) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid value",
			fmt.Sprintf("%s must be one of %s, got %q.", req.Path, strings.Join(v.values, ", "), value),
		)
	}
}

// jsonObjectStringValidator rejects a String attribute that is not a JSON object at plan time. Null/unknown pass.
type jsonObjectStringValidator struct{}

// JSONObjectString returns a validator that ensures a String attribute holds a JSON object.
func JSONObjectString() validator.String { return jsonObjectStringValidator{} }

func (v jsonObjectStringValidator) Description(_ context.Context) string {
	return "value must be a JSON object"
}

func (v jsonObjectStringValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v jsonObjectStringValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(req.ConfigValue.ValueString()), &obj); err != nil || obj == nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value",
			fmt.Sprintf("%s must be a JSON object (use jsonencode({...})).", req.Path))
	}
}

// wholeDaysInHoursValidator rejects an hours value the backend cannot store: it keeps whole days only.
type wholeDaysInHoursValidator struct{}

// WholeDaysInHours returns a validator that ensures an Int64 hours attribute is a positive multiple of 24.
func WholeDaysInHours() validator.Int64 { return wholeDaysInHoursValidator{} }

func (v wholeDaysInHoursValidator) Description(_ context.Context) string {
	return "value must be a positive multiple of 24 (whole days)"
}

func (v wholeDaysInHoursValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v wholeDaysInHoursValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if h := req.ConfigValue.ValueInt64(); h <= 0 || h%24 != 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value", fmt.Sprintf(
			"%s must be a positive multiple of 24: the backend stores the rotation interval in whole days, got %d (use %d).",
			req.Path, h, max(24, (h+23)/24*24)))
	}
}

// atLeastValidator rejects an Int64 below a minimum the backend enforces.
type atLeastValidator struct{ min int64 }

// AtLeast returns a validator that ensures an Int64 attribute is at least min.
func AtLeast(min int64) validator.Int64 { return atLeastValidator{min: min} }

func (v atLeastValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be at least %d", v.min)
}

func (v atLeastValidator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v atLeastValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if n := req.ConfigValue.ValueInt64(); n < v.min {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value", fmt.Sprintf("%s must be at least %d, got %d.", req.Path, v.min, n))
	}
}

// int64BetweenValidator rejects an Int64 attribute outside [min, max] at plan time, mirroring a backend bound.
// Null/unknown values pass.
type int64BetweenValidator struct{ min, max int64 }

// Int64Between returns a validator that ensures an Int64 attribute is between min and max, inclusive.
func Int64Between(min, max int64) validator.Int64 { return int64BetweenValidator{min: min, max: max} }

func (v int64BetweenValidator) Description(_ context.Context) string {
	return fmt.Sprintf("value must be between %d and %d", v.min, v.max)
}

func (v int64BetweenValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v int64BetweenValidator) ValidateInt64(_ context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if value := req.ConfigValue.ValueInt64(); value < v.min || value > v.max {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid value",
			fmt.Sprintf("%s must be between %d and %d, got %d.", req.Path, v.min, v.max, value),
		)
	}
}
