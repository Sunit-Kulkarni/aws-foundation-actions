package workload

import (
	"errors"
	"slices"
	"strings"

	"github.com/aws/smithy-go"
)

// refusals are the codes AWS's services answer with when the caller isn't
// allowed. Each service has its own.
var refusals = []string{
	"AccessDenied", "AccessDeniedException", "UnauthorizedOperation", "Client.UnauthorizedOperation",
	"AuthorizationError", "AuthorizationErrorException", "UnauthorizedAccess", "NotAuthorized",
}

// Refused says whether AWS answered that the caller isn't allowed. A run
// that checks a role has to tell that apart from every other failure: a
// throttle, a thing that isn't there, a request that is wrong.
func Refused(err error) bool {
	var answered smithy.APIError
	return errors.As(err, &answered) && slices.Contains(refusals, answered.ErrorCode())
}

// Reason is AWS's own words for an error, without the request's ID, for a
// person to read. It is empty for an error that isn't AWS's.
func Reason(err error) string {
	var answered smithy.APIError
	if !errors.As(err, &answered) {
		return ""
	}
	return strings.TrimSpace(answered.ErrorCode() + ": " + answered.ErrorMessage())
}

// isCode says whether err is an answer from AWS with the code.
func isCode(err error, code string) bool {
	var answered smithy.APIError
	return errors.As(err, &answered) && answered.ErrorCode() == code
}
