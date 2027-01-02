package images

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/aws/smithy-go"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// Answer is what the registry said to a request it didn't take. Code is
// the registry's own, or the status in words for an answer that gave none.
type Answer struct {
	// To is the request it answered, such as Tagging.
	To            string
	Status        int
	Code, Message string
}

// Tagging is the request that puts an image under a tag: the last of a
// push, and the one a registry turns away when the tag is taken.
const Tagging = "tag the image"

// kept says whether an answer shows that the registry was asked to move a
// tag and wouldn't. It has to be an answer to the request that tags, and
// one that says the request itself was wrong: not a refusal, which is
// about the role, and not a throttle or a failure of the registry's, after
// which nothing is known. How the answer is worded decides nothing.
func kept(err error) bool {
	var answered *Answer
	return errors.As(err, &answered) && answered.To == Tagging && !refused(err) &&
		answered.Status >= 400 && answered.Status < 500 && answered.Status != http.StatusTooManyRequests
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

// read makes an Answer of a response the registry gave in place of the one
// wanted. Without a reason of the registry's, it is named by its status,
// and never by whatever else its body held.
func read(to string, response *http.Response) *Answer {
	answer := &Answer{To: to, Status: response.StatusCode, Code: http.StatusText(response.StatusCode)}
	var said struct {
		Errors []struct{ Code, Message string }
	}
	content, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	if json.Unmarshal(content, &said) == nil && len(said.Errors) > 0 && said.Errors[0].Code != "" {
		answer.Code, answer.Message = said.Errors[0].Code, said.Errors[0].Message
	}
	return answer
}
