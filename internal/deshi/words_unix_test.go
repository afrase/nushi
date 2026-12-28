//go:build unix

package deshi

import (
	"testing"

	harness "github.com/afrase/deshi"
)

// Each failure that a request may be sent again after has words of its own,
// which the Retried mark keeps.
func TestEveryRetryHasAReason(t *testing.T) {
	seen := map[string]harness.ErrorKind{shortly("brand new"): "brand new"}
	for _, kind := range []harness.ErrorKind{
		harness.KindRateLimit, harness.KindOverloaded, harness.KindServerError, harness.KindBroken, harness.KindUnreachable,
		harness.KindRefused, harness.KindNotFound, harness.KindTooBig, harness.KindNoSummary,
	} {
		why := shortly(kind)
		if other, ok := seen[why]; ok {
			t.Errorf("%q and %q both say %q", kind, other, why)
		}
		seen[why] = kind
	}
}
