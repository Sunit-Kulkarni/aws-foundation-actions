// Package signin checks who a workflow's job is signed in to AWS as.
//
// The job signs in with AWS's own action,
// aws-actions/configure-aws-credentials, which trades the job's GitHub
// token for a role. This package doesn't do that again. It asks AWS who the
// job then is and compares the answer with the role, the account and the
// session the job meant, so that a job never goes on as someone else.
package signin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// STS is the part of AWS's client that this package uses.
type STS interface {
	GetCallerIdentity(context.Context, *sts.GetCallerIdentityInput, ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error)
}

// Verify checks that the job is signed in as the role it meant to be, in
// the account it meant. The client is one that uses the job's credentials.
// A session that isn't empty is checked too: it is the name the job gave
// the action for its session.
func Verify(ctx context.Context, client STS, role, session string) error {
	wantAccount, wantName, err := parseRole(role)
	if err != nil {
		return err
	}
	who, err := client.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return fmt.Errorf("ask AWS who the job is: %w", err)
	}
	// A session of a role is arn:aws:sts::<account>:assumed-role/<role>/<session>.
	got := strings.Split(aws.ToString(who.Arn), ":")
	if len(got) != 6 || got[4] != wantAccount || aws.ToString(who.Account) != wantAccount {
		return errors.New("the job is signed in to another account than the role's")
	}
	resource := strings.Split(got[5], "/")
	if len(resource) != 3 || resource[0] != "assumed-role" || resource[1] != wantName {
		return fmt.Errorf("the job is signed in as %s, not as the role %s", got[5], wantName)
	}
	if session != "" && resource[2] != session {
		return fmt.Errorf("the job's session is %s, not %s", resource[2], session)
	}
	return nil
}

// parseRole returns the account and the name of a role's ARN. A role under
// a path is named by what follows its last slash.
func parseRole(role string) (account, name string, err error) {
	parts := strings.Split(role, ":")
	if len(parts) != 6 || parts[0] != "arn" || parts[2] != "iam" || !strings.HasPrefix(parts[5], "role/") {
		return "", "", errors.New("the role is not the ARN of an IAM role")
	}
	name = parts[5][strings.LastIndex(parts[5], "/")+1:]
	if parts[4] == "" || name == "" {
		return "", "", errors.New("the role is not the ARN of an IAM role")
	}
	return parts[4], name, nil
}
