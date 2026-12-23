package resources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	mazevault "mazevault.com/sdks/go"
)

// removedOnNotFound drops the resource from state when Read got a 404 and reports whether it did;
// any other error is left to the caller to report, so a 5xx or 403 never loses state.
func removedOnNotFound(ctx context.Context, err error, resp *resource.ReadResponse) bool {
	if !mazevault.IsNotFoundError(err) {
		return false
	}
	resp.State.RemoveResource(ctx)
	return true
}

// ignoreNotFound treats a 404 from Delete as success: the object is already gone.
func ignoreNotFound(err error) error {
	if mazevault.IsNotFoundError(err) {
		return nil
	}
	return err
}
