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
	"fmt"
	"regexp"
	"slices"
	"strings"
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

// roles are the roles in the order the foundation makes them. The list
// decides which parameters a read requires, so no caller can change it.
var roles = []string{DeployRole, ExecutionRole, MigrateExecutionRole, TaskRole}

// Roles lists the roles the foundation makes for an application, in the
// order it makes them. Each call returns a list of the caller's own.
func Roles() []string { return slices.Clone(roles) }

// MaxApplicationName keeps the longest role name within IAM's 64 characters.
const MaxApplicationName = 64 - len(rolePrefix) - len("-"+MigrateExecutionRole)

// maxTargetGroupName is Elastic Load Balancing's limit.
const maxTargetGroupName = 32

var (
	applicationName = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	part            = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// databaseName is a name as the foundation's database project takes it.
	databaseName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,54}$`)
)

// Application is an application's name, as the foundation lists it.
type Application struct{ name string }

// NewApplication checks a name by the foundation's rules: a lowercase
// letter, then lowercase letters, digits and single hyphens, short enough
// for a role's name. It also refuses the names the foundation refuses
// because they would reach what isn't an application's own.
func NewApplication(name string) (Application, error) {
	switch {
	case !applicationName.MatchString(name) || len(name) > MaxApplicationName:
		return Application{}, fmt.Errorf("application %q: use a lowercase letter, then lowercase letters, digits and single hyphens, %d characters at most", name, MaxApplicationName)
	case name == "foundation" || name == "rds-db-credentials" || strings.HasPrefix(name, "aws"):
		return Application{}, fmt.Errorf("application %q is a name the foundation or AWS keeps, or starts with aws", name)
	case strings.HasSuffix(name, "-migrate"):
		return Application{}, fmt.Errorf("application %q ends with -migrate, which is how an application's migration role is named", name)
	}
	return Application{name: name}, nil
}

// Name is the application's name.
func (a Application) Name() string { return a.name }

// Cluster is the name of the application's ECS cluster. Its services and
// tasks are its own by being in it.
func (a Application) Cluster() string { return a.name }

// TaskDefinition is the family of one of the application's task
// definitions, such as the one for a service or for its migration.
func (a Application) TaskDefinition(of string) (string, error) {
	if err := checkPart("task definition", of); err != nil {
		return "", err
	}
	return a.name + "-" + of, nil
}

// TargetGroup is the name of one of the application's target groups.
func (a Application) TargetGroup(of string) (string, error) {
	if err := checkPart("target group", of); err != nil {
		return "", err
	}
	name := a.name + "-" + of
	if len(name) > maxTargetGroupName {
		return "", fmt.Errorf("target group %q has %d characters; Elastic Load Balancing allows %d", name, len(name), maxTargetGroupName)
	}
	return name, nil
}

// LogGroup is the name of one of the application's log groups.
func (a Application) LogGroup(of string) (string, error) {
	if err := checkPart("log group", of); err != nil {
		return "", err
	}
	return "/" + a.name + "/" + of, nil
}

// Secret is the name of one of the application's own secrets, such as the
// key that signs calls between its services.
func (a Application) Secret(of string) (string, error) {
	if err := checkPart("secret", of); err != nil {
		return "", err
	}
	return a.name + "/" + of, nil
}

// Repository is the name of the image repository of one of the
// application's services, in the registry that holds its images.
func (a Application) Repository(service string) (string, error) {
	if err := checkPart("repository", service); err != nil {
		return "", err
	}
	return a.name + "/" + service, nil
}

// Tags are the tags that mark a resource as the application's.
func (a Application) Tags() map[string]string {
	return map[string]string{ApplicationTag: a.name}
}

// Role is the name of one of the roles the foundation makes for the
// application: one of those Roles lists.
func (a Application) Role(role string) string {
	return rolePrefix + a.name + "-" + role
}

// Parameters is the path under which the foundation publishes what it made
// for the application.
func (a Application) Parameters() string {
	return ApplicationsParameters + "/" + a.name
}

// checkPart refuses what can't end a name: a part is lowercase letters,
// digits and single hyphens, so that a name can't reach outside its own.
func checkPart(kind, name string) error {
	if !part.MatchString(name) {
		return fmt.Errorf("%s %q: use lowercase letters, digits and single hyphens", kind, name)
	}
	return nil
}
