package workload

import (
	"errors"
	"maps"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

func TestParametersAreReadPageByPage(t *testing.T) {
	_, f := booking(t)
	f.pages = []map[string]string{
		{"/foundation/network/vpc/id": "vpc-1", "/foundation/network/zones": "a,b"},
		{"/foundation/network/environment": "staging"},
	}
	got, err := Parameters{SSM: f}.ByPath(t.Context(), "/foundation/network")
	want := map[string]string{"/foundation/network/vpc/id": "vpc-1", "/foundation/network/zones": "a,b", "/foundation/network/environment": "staging"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("ByPath() = %v, %v", got, err)
	}
	asked := f.asked["GetParametersByPath"].(*ssm.GetParametersByPathInput)
	if len(f.calls) != 2 || *asked.Path != "/foundation/network" || !aws.ToBool(asked.Recursive) || aws.ToString(asked.NextToken) != "more" {
		t.Errorf("read in %d pages, last asked %+v", len(f.calls), asked)
	}
	// It is what the contract package reads through.
	var _ contract.Store = Parameters{}
	f.fail["GetParametersByPath"] = errors.New("no network")
	if _, err := (Parameters{SSM: f}).ByPath(t.Context(), "/foundation/network"); err == nil {
		t.Error("a failure was swallowed")
	}
}
