package contract

import (
	"fmt"
	"regexp"
	"strings"
)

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

// ReleaseRepository is the name of the repository that holds the released
// images of one of the application's services. The role that pushes is
// refused there: a release is put there by a role that promotes.
func (a Application) ReleaseRepository(service string) (string, error) {
	if err := checkPart("repository", service); err != nil {
		return "", err
	}
	return a.name + "/release/" + service, nil
}

// RegistryAddress is the address of an account's image registry in a
// Region that serves IPv6 and IPv4. A task with IPv6 only can reach no
// other, so it is the one address an image is named by.
func RegistryAddress(account, region string) string {
	return account + ".dkr-ecr." + region + ".on.aws"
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
