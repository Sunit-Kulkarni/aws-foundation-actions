// Package workload tries what an application's role may do in the account
// it deploys to. Each trial makes one of the application's own things,
// named or tagged as the contract package says, and removes it again. What
// it reports is AWS's answer: allowed or refused.
//
// It is for checking a role before an application's first deployment, and
// for nothing else. It keeps nothing in place and is no way to deploy: an
// application's real resources are made by its own deployment tool.
//
// A trial is run as the application's own role to see that it is allowed
// its own, and with another application's name to see that it is refused
// another's.
//
// AWS is reached through the small interfaces in this file, so that every
// test runs without it.
package workload

import (
	"context"
	"crypto/rand"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// Workload is one application in one account, and the clients that reach
// the account as the role being tried.
type Workload struct {
	App      contract.Application
	ECS      ECS
	Logs     Logs
	Secrets  Secrets
	EC2      EC2
	CloudMap CloudMap
	ELB      ELB
	// Run marks what this Workload's trials make, in place of four
	// characters drawn at random for each trial. A test sets it.
	Run string
	// Pause waits between two looks at something AWS is still doing. Nil
	// waits for real; a test hands in one that doesn't.
	Pause func(context.Context, time.Duration) error
}

// mark tells one trial's things from another's. It is four characters, so
// that it fits after the longest application name in a target group's 32.
var mark = regexp.MustCompile(`^[a-z0-9]{4}$`)

// own returns the mark of one trial: the Workload's Run, or four characters
// drawn at random.
//
// Everything a trial makes, except the cluster, carries the mark in its
// name. Two trials that overlap then never make the same thing, so neither
// removes the other's, and no trial takes a name an application uses.
func (w Workload) own() (string, error) {
	if w.Run != "" {
		if !mark.MatchString(w.Run) {
			return "", fmt.Errorf("the run's mark %q isn't four lowercase letters or digits", w.Run)
		}
		return w.Run, nil
	}
	// Four of 32 characters: about a million marks. Two trials that draw
	// the same one would share a name, which is why a caller that can keep
	// one application's trials from overlapping should.
	return strings.ToLower(rand.Text())[:4], nil
}

func (w Workload) pause(ctx context.Context, d time.Duration) error {
	if w.Pause != nil {
		return w.Pause(ctx, d)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
