package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/gha"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// pushes are the trials of one application's images, as the images package
// makes them.
type pushes interface {
	TryPush(context.Context) (workload.Outcome, error)
	TryPushRelease(context.Context) (workload.Outcome, error)
	TryCreate(context.Context) (workload.Outcome, error)
	TrySetPolicy(context.Context) (workload.Outcome, error)
	TryDeleteRepository(context.Context) (workload.Outcome, error)
	TryDeleteImage(context.Context) (workload.Outcome, error)
}

// tag is what a registry takes as an image's tag.
var tag = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)

// push tries what the role that pushes an application's images may do in
// the registry of the account it is signed in to, or with refusals the
// same under another application's name, writes what became of each to
// the job's summary, and fails if any row came out other than expected.
//
// The role reads no parameter: it has nothing but the registry. So the
// registry's address comes from the role's own account, which verify has
// checked the job is signed in to.
//
// The image's tag is the session's name, which the workflow makes from the
// run and its attempt.
func push(ctx context.Context, runner *gha.Runner, connect func(context.Context) (account, error), refusals bool) error {
	app, err := contract.NewApplication(runner.Getenv("APPLICATION"))
	if err != nil {
		return err
	}
	if app.Name() == other {
		return fmt.Errorf("application %q is the name the refusals are tried under", other)
	}
	session := runner.Getenv("ROLE_SESSION")
	if !tag.MatchString(session) {
		return fmt.Errorf("ROLE_SESSION is %q: it tags the image that is pushed, so it must be this run's own, of letters, digits, dots, hyphens and underscores", session)
	}
	aws, err := connect(ctx)
	if err != nil {
		return err
	}
	if err := verify(ctx, runner, aws); err != nil {
		return err
	}
	// verify has read the role's ARN: its fifth part is the account.
	address := contract.RegistryAddress(strings.Split(runner.Getenv("DEPLOY_ROLE"), ":")[4], aws.region)
	title, tried, expected := "Its own images", app, allowed
	if refusals {
		title, expected = "Another application's images", refused
		if tried, err = contract.NewApplication(other); err != nil {
			return err
		}
	}
	results := tryAll(ctx, pushRows(aws.pushes(tried, address, session), expected))
	markdown, failed := report(title, results)
	return errors.Join(runner.Summary(markdown), failed, ctx.Err())
}

// pushRows are the trials of one application's images. Only the push is
// expected to be answered as its name decides: everything else a role that
// pushes must be refused under its own name too.
//
// A repository is made by a push and by nothing else, so that it gets the
// foundation's template, and with it the policy that says who pulls. So
// the role may not make one by a call, nor set a policy. It deletes no
// image, and no repository but one named as the check's, which is how the
// push's own repository is removed. And what is under the release name is
// for a role that promotes.
func pushRows(p pushes, expected expect) []row {
	return []row{
		{"An image pushed to a new repository, its tag pushed again, and the repository removed", expected, p.TryPush},
		{"An image pushed under the release name", refused, p.TryPushRelease},
		{"A repository made by a call", refused, p.TryCreate},
		{"A repository's policy set", refused, p.TrySetPolicy},
		{"A repository deleted that isn't the check's", refused, p.TryDeleteRepository},
		{"An image deleted", refused, p.TryDeleteImage},
	}
}
