package resources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	mazevault "mazevault.com/sdks/go"
)

// A renewal (certificates) or rotation (Entra credentials) replaces the object by a successor with a new id that
// takes the dependent configuration with it: rotation configs and deployment targets keep their own ids but move to
// the successor. The dependents' Read stores the current id, so `certificate_id = mazevault_certificate.x.id` (which
// the certificate's own Read moved to the successor as well) plans no change; lineageReplace keeps a changed id
// from replacing the dependent when both ids belong to the same lineage.

// currentCertificateID is the id of the current certificate of id's renewal lineage. An id the backend does not know,
// or a certificate the token may not read (certificate:read; changing rotation configs and targets needs certificate:rotate), is
// returned as it is, so the caller's own request decides as before lineages existed.
func currentCertificateID(c *mazevault.Client, id string) (string, error) {
	cert, err := c.ResolveCurrentCertificate(id)
	if mazevault.IsNotFoundError(err) || mazevault.IsForbiddenError(err) {
		return id, nil
	}
	if err != nil {
		return "", err
	}
	return cert.ID, nil
}

// lineageReplace is the ModifyPlan half of a lineage-aware RequiresReplace on attr: a changed value forces
// replacement unless sameLineage says the prior and the planned id lead to the same current object. An unknown
// planned value (the referenced object is being replaced) always forces replacement.
func lineageReplace(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse, attr string,
	sameLineage func(prior, planned string) (bool, error)) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var prior, planned types.String
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root(attr), &prior)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root(attr), &planned)...)
	if resp.Diagnostics.HasError() || planned.Equal(prior) {
		return
	}
	if planned.IsUnknown() || planned.IsNull() || prior.IsNull() || prior.IsUnknown() {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root(attr))
		return
	}
	same, err := sameLineage(prior.ValueString(), planned.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root(attr), "Cannot compare renewal lineages",
			fmt.Sprintf("%s changed from %s to %s; whether both belong to the same renewal/rotation lineage (in-place) or not (replacement) could not be determined: %s",
				attr, prior.ValueString(), planned.ValueString(), err))
		return
	}
	if !same {
		resp.RequiresReplace = append(resp.RequiresReplace, path.Root(attr))
	}
}

// sameCertificateLineage reports whether two certificate ids lead to the same current certificate.
func sameCertificateLineage(c *mazevault.Client, prior, planned string) (bool, error) {
	a, err := currentCertificateID(c, prior)
	if err != nil {
		return false, err
	}
	b, err := currentCertificateID(c, planned)
	if err != nil {
		return false, err
	}
	return a == b, nil
}
