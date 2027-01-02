package workload

import (
	"errors"
	"regexp"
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

// notAllowed finds what a refusal was of, in the sentence most of AWS's
// services answer with.
var notAllowed = regexp.MustCompile(`is not authorized to perform: (\S+) on resource: (\S+)`)

// maxReason is how much of a reason that isn't in that sentence is kept.
const maxReason = 200

// Reason says what AWS refused, for a person to read: its code, and the
// action and the resource if AWS named them. It is empty for an error that
// isn't AWS's.
//
// AWS's own message says more than a reader needs, and a run's summary can
// be public: it names the role and its session, and Amazon EC2 adds an
// encoded message, an ID and a link to the console. None of that is kept.
// A message that doesn't name an action and a resource is kept up to its
// first sentence, and only if it names no user, role or ARN: otherwise the
// code stands alone, as it does for an answer with no message.
func Reason(err error) string {
	var answered smithy.APIError
	if !errors.As(err, &answered) {
		return ""
	}
	message := answered.ErrorMessage()
	if message == "" {
		return answered.ErrorCode()
	}
	if found := notAllowed.FindStringSubmatch(message); found != nil {
		return answered.ErrorCode() + ": not allowed " + found[1] + " on " + found[2]
	}
	// A message of another shape is kept only if it names no one: its
	// first sentence, short. One that names a user, a role or any ARN is
	// dropped, and the code stands alone.
	for _, names := range []string{"arn:", "User", "user", "role", "Role", "session"} {
		if strings.Contains(message, names) {
			return answered.ErrorCode()
		}
	}
	for _, end := range []string{". ", " Go to https://", " Encoded authorization failure message"} {
		if at := strings.Index(message, end); at >= 0 {
			message = message[:at]
		}
	}
	if len(message) > maxReason {
		message = message[:maxReason] + "…"
	}
	return strings.TrimSpace(answered.ErrorCode() + ": " + message)
}

// isCode says whether err is an answer from AWS with the code.
func isCode(err error, code string) bool {
	var answered smithy.APIError
	return errors.As(err, &answered) && answered.ErrorCode() == code
}
