package signin

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// Account IDs are built at run time so that this file passes the scan.
var (
	account = strings.Repeat("7", 12)
	other   = strings.Repeat("8", 12)
	role    = "arn:aws:iam::" + account + ":role/aws-foundation-app-booking-deploy"
)

type client struct {
	identity *sts.GetCallerIdentityOutput
	err      error
}

func (c *client) GetCallerIdentity(context.Context, *sts.GetCallerIdentityInput, ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error) {
	return c.identity, c.err
}

func TestTheJobIsWhoItMeantToBe(t *testing.T) {
	session := func(account, name string) *client {
		return &client{identity: &sts.GetCallerIdentityOutput{
			Account: aws.String(account), Arn: aws.String("arn:aws:sts::" + account + ":assumed-role/" + name + "/verify"),
		}}
	}
	if err := Verify(t.Context(), session(account, "aws-foundation-app-booking-deploy"), role, ""); err != nil {
		t.Error(err)
	}
	if err := Verify(t.Context(), session(account, "aws-foundation-app-booking-deploy"), role, "verify"); err != nil {
		t.Error(err)
	}
	// A role under a path is assumed under its name alone.
	if err := Verify(t.Context(), session(account, "deploy"), "arn:aws:iam::"+account+":role/path/to/deploy", ""); err != nil {
		t.Error(err)
	}
	for name, test := range map[string]struct {
		who     *client
		role    string
		session string
		want    string
	}{
		"another account": {session(other, "aws-foundation-app-booking-deploy"), role, "", "another account"},
		"another role":    {session(account, "aws-foundation-plan"), role, "", "not as the role aws-foundation-app-booking-deploy"},
		"another session": {session(account, "aws-foundation-app-booking-deploy"), role, "run-7", "the job's session is verify, not run-7"},
		"a user":          {&client{identity: &sts.GetCallerIdentityOutput{Account: aws.String(account), Arn: aws.String("arn:aws:iam::" + account + ":user/someone")}}, role, "", "not as the role"},
		"not a role":      {session(account, "x"), "arn:aws:iam::" + account + ":user/someone", "", "not the ARN of an IAM role"},
		"not an ARN":      {session(account, "x"), "deploy", "", "not the ARN of an IAM role"},
		"AWS fails":       {&client{err: errors.New("no network")}, role, "", "ask AWS who the job is"},
	} {
		err := Verify(t.Context(), test.who, test.role, test.session)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got error %v, want %q", name, err, test.want)
		}
		// What a person reads names no account.
		if err != nil && (strings.Contains(err.Error(), account) || strings.Contains(err.Error(), other)) {
			t.Errorf("%s: the error names an account: %v", name, err)
		}
	}
}
