package workload

import (
	"context"
	"errors"
	"testing"
)

func TestRefusalsAreToldApartFromOtherFailures(t *testing.T) {
	for _, refusal := range []string{"AccessDenied", "AccessDeniedException", "UnauthorizedOperation", "AuthorizationError"} {
		if err := code(refusal); !Refused(err) || !Refused(errors.Join(errors.New("wrapped"), err)) {
			t.Errorf("%s isn't read as a refusal", refusal)
		}
	}
	for _, other := range []error{nil, errors.New("no network"), code("ThrottlingException"), code("ResourceAlreadyExistsException"), context.Canceled} {
		if Refused(other) {
			t.Errorf("%v is read as a refusal", other)
		}
	}
	if got := Reason(code("AccessDenied")); got != "AccessDenied: as AWS says it" {
		t.Errorf("Reason() = %q", got)
	}
	if got := Reason(errors.New("no network")); got != "" {
		t.Errorf("Reason() of an error that isn't AWS's = %q", got)
	}
}
