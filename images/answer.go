package images

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/aws/smithy-go"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// Answer is what the registry said to a request it didn't take. Code is
// the registry's own, or the status in words for an answer that gave none.
type Answer struct {
	Status        int
	Code, Message string
}

func (a *Answer) Error() string {
	return fmt.Sprintf("the registry answered %d %s", a.Status, workload.Reason(a))
}

// ErrorCode, ErrorMessage and ErrorFault make an Answer read as one of
// AWS's, so that its reason is cut down the same way.
func (a *Answer) ErrorCode() string             { return a.Code }
func (a *Answer) ErrorMessage() string          { return a.Message }
func (a *Answer) ErrorFault() smithy.ErrorFault { return smithy.FaultClient }

// refused says whether AWS or the registry answered that the caller isn't
// allowed. The registry says so with 403, and the code DENIED.
func refused(err error) bool {
	var answered *Answer
	if errors.As(err, &answered) {
		return answered.Status == http.StatusForbidden || answered.Code == "DENIED"
	}
	return workload.Refused(err)
}

// kept says whether the registry turned an image away because its tag is
// taken and can't be moved.
func kept(err error) bool {
	var answered *Answer
	return errors.As(err, &answered) && !refused(err) &&
		(answered.Code == "TAG_INVALID" || strings.Contains(answered.Message, "immutable"))
}

// read makes an Answer of a response the registry gave in place of the one
// wanted. Without a reason of the registry's, it is named by its status,
// and never by whatever else its body held.
func read(response *http.Response) *Answer {
	answer := &Answer{Status: response.StatusCode, Code: http.StatusText(response.StatusCode)}
	var said struct {
		Errors []struct{ Code, Message string }
	}
	content, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	if json.Unmarshal(content, &said) == nil && len(said.Errors) > 0 && said.Errors[0].Code != "" {
		answer.Code, answer.Message = said.Errors[0].Code, said.Errors[0].Message
	}
	return answer
}
