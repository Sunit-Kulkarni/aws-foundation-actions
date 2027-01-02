// Package contract is what the foundation promises an application, and
// what it asks of one: the names of the parameters it publishes, the names
// an application gives its own things, the tag that says whose a thing is,
// and the roles the foundation makes for it.
//
// An application's pipeline is allowed what is its own by these names and
// this tag, and is refused anything else. So a deployment that names a
// thing otherwise fails, and this package is where the right name comes from.
//
// It holds names only. It reaches nothing in AWS.
package contract

import (
	"slices"
)

// The paths under which the foundation publishes what an application reads,
// as SSM parameters in the account and Region the application deploys to.
const (
	NetworkParameters      = "/foundation/network"
	IngressParameters      = "/foundation/ingress"
	DatabaseParameters     = "/foundation/database"
	ApplicationsParameters = "/foundation/applications"
)

// The tiers of an account's network. Each has subnets and a security group.
const (
	LoadBalancerTier = "load-balancer"
	AppTier          = "app"
	DatabaseTier     = "database"
)

// ApplicationTag is the key of the tag that says whose a resource is, where
// AWS names the resource only by an ID: a security group, a rule on the
// shared listener, a Cloud Map namespace. Its value is the application's
// name, and it must be set when the resource is made.
const ApplicationTag = "application"

// LoadBalancer is the name of the load balancer that the applications of an
// account share. An application adds rules to its listener and to no other.
const LoadBalancer = "foundation"

// rolePrefix starts the name of every role the foundation makes for an
// application. Nobody else in the account can change a role so named.
const rolePrefix = "aws-foundation-app-"

// The roles the foundation makes for an application.
const (
	// DeployRole is the one its pipeline assumes.
	DeployRole = "deploy"
	// ExecutionRole starts a service's task: it reads the password of the
	// login that reads and writes rows, and the application's own secrets.
	ExecutionRole = "execution"
	// MigrateExecutionRole starts a migration: it reads the password of
	// the login that owns the database, and nothing else.
	MigrateExecutionRole = "migrate-execution"
	// TaskRole is what the application's code may do in AWS.
	TaskRole = "task"
)

// PushRole is the role an application's pipeline pushes its images with.
// The foundation makes it in the account that holds the images, and not in
// the ones the application deploys to, so it is none of Roles.
const PushRole = "push"

// roles are the roles in the order the foundation makes them. The list
// decides which parameters a read requires, so no caller can change it.
var roles = []string{DeployRole, ExecutionRole, MigrateExecutionRole, TaskRole}

// Roles lists the roles the foundation makes for an application, in the
// order it makes them. Each call returns a list of the caller's own.
func Roles() []string { return slices.Clone(roles) }
