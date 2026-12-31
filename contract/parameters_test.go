package contract

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"
)

// store is an account's parameters, as the foundation would publish them.
type store struct {
	values map[string]string
	err    error
	asked  []string
}

func (s *store) ByPath(_ context.Context, path string) (map[string]string, error) {
	s.asked = append(s.asked, path)
	if s.err != nil {
		return nil, s.err
	}
	found := map[string]string{}
	for name, value := range s.values {
		if strings.HasPrefix(name, path+"/") {
			found[name] = value
		}
	}
	return found, nil
}

// published is every parameter the foundation writes, for an account with a
// network, a front door, a cluster with one database, and one application.
var published = map[string]string{
	"/foundation/network/environment":                   "staging",
	"/foundation/network/vpc/id":                        "vpc-1",
	"/foundation/network/vpc/ipv4-range":                "10.0.0.0/20",
	"/foundation/network/vpc/ipv6-range":                "2001:db8::/56",
	"/foundation/network/zones":                         "use2-az1,use2-az2",
	"/foundation/network/subnets/load-balancer":         "subnet-l1,subnet-l2",
	"/foundation/network/subnets/app":                   "subnet-a1,subnet-a2",
	"/foundation/network/subnets/database":              "subnet-d1,subnet-d2",
	"/foundation/network/security-groups/load-balancer": "sg-l",
	"/foundation/network/security-groups/app":           "sg-a",
	"/foundation/network/security-groups/database":      "sg-d",
	"/foundation/network/database-subnet-group":         "aws-foundation",

	"/foundation/ingress/listener/arn":             "arn:listener",
	"/foundation/ingress/load-balancer/arn":        "arn:balancer",
	"/foundation/ingress/vpc-origin/id":            "vo-1",
	"/foundation/ingress/distribution/id":          "dist-1",
	"/foundation/ingress/distribution/domain-name": "d1.cloudfront.net",

	"/foundation/database/endpoint":            "writer.internal",
	"/foundation/database/reader-endpoint":     "reader.internal",
	"/foundation/database/port":                "5432",
	"/foundation/database/cluster/id":          "foundation",
	"/foundation/database/cluster/resource-id": "cluster-ABC",
	"/foundation/database/master-secret/arn":   "arn:master",
	"/foundation/database/kms-key/arn":         "arn:key",

	"/foundation/database/applications/appointments/database":           "appointments",
	"/foundation/database/applications/appointments/login":              "appointments",
	"/foundation/database/applications/appointments/secret/arn":         "arn:secret",
	"/foundation/database/applications/appointments/migrate-login":      "appointments_migrate",
	"/foundation/database/applications/appointments/migrate-secret/arn": "arn:migrate",
	"/foundation/database/applications/appointments/read-login":         "appointments_read",
	"/foundation/database/applications/appointments/read-secret/arn":    "arn:read",

	"/foundation/applications/booking/roles/deploy/arn":            "arn:deploy",
	"/foundation/applications/booking/roles/execution/arn":         "arn:execution",
	"/foundation/applications/booking/roles/migrate-execution/arn": "arn:migrate-execution",
	"/foundation/applications/booking/roles/task/arn":              "arn:task",
	"/foundation/applications/booking/images/registry":             "registry.example.com",
}

func account() *store { return &store{values: maps.Clone(published)} }

func TestEverythingTheFoundationPublishesIsRead(t *testing.T) {
	ctx, s := t.Context(), account()
	network, err := ReadNetwork(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Network{
		Environment: "staging", VPC: "vpc-1", IPv4Range: "10.0.0.0/20", IPv6Range: "2001:db8::/56",
		Zones: []string{"use2-az1", "use2-az2"}, DatabaseSubnetGroup: "aws-foundation",
		Subnets: map[string][]string{
			"load-balancer": {"subnet-l1", "subnet-l2"}, "app": {"subnet-a1", "subnet-a2"}, "database": {"subnet-d1", "subnet-d2"},
		},
		SecurityGroups: map[string]string{"load-balancer": "sg-l", "app": "sg-a", "database": "sg-d"},
	}); !reflect.DeepEqual(network, want) {
		t.Errorf("network = %+v\nwant      %+v", network, want)
	}

	door, err := ReadFrontDoor(ctx, s)
	if want := (FrontDoor{Listener: "arn:listener", LoadBalancer: "arn:balancer", VPCOrigin: "vo-1", Distribution: "dist-1", DomainName: "d1.cloudfront.net"}); err != nil || door != want {
		t.Errorf("front door = %+v, %v", door, err)
	}

	cluster, err := ReadCluster(ctx, s)
	if want := (Cluster{Endpoint: "writer.internal", ReaderEndpoint: "reader.internal", Port: 5432, ID: "foundation", ResourceID: "cluster-ABC", MasterSecret: "arn:master", Key: "arn:key"}); err != nil || cluster != want {
		t.Errorf("cluster = %+v, %v", cluster, err)
	}

	database, err := ReadDatabase(ctx, s, "appointments")
	if want := (Database{
		Name: "appointments", Login: "appointments", Secret: "arn:secret",
		MigrateLogin: "appointments_migrate", MigrateSecret: "arn:migrate", ReadLogin: "appointments_read", ReadSecret: "arn:read",
	}); err != nil || database != want {
		t.Errorf("database = %+v, %v", database, err)
	}

	a, err := NewApplication("booking")
	if err != nil {
		t.Fatal(err)
	}
	given, err := a.Read(ctx, s)
	if want := (Given{Registry: "registry.example.com", Roles: map[string]string{
		"deploy": "arn:deploy", "execution": "arn:execution", "migrate-execution": "arn:migrate-execution", "task": "arn:task",
	}}); err != nil || !reflect.DeepEqual(given, want) {
		t.Errorf("given = %+v, %v", given, err)
	}

	// Each was asked for by its own path, and nothing else was.
	want := []string{
		"/foundation/network", "/foundation/ingress", "/foundation/database",
		"/foundation/database/applications/appointments", "/foundation/applications/booking",
	}
	if !reflect.DeepEqual(s.asked, want) {
		t.Errorf("asked for %v, want %v", s.asked, want)
	}
}

// Every published parameter is one this package reads, so that a name the
// foundation adds or renames shows here.
func TestNoPublishedParameterGoesUnread(t *testing.T) {
	for name := range published {
		s := account()
		delete(s.values, name)
		var err error
		switch {
		case strings.HasPrefix(name, "/foundation/network/"):
			_, err = ReadNetwork(t.Context(), s)
		case strings.HasPrefix(name, "/foundation/ingress/"):
			_, err = ReadFrontDoor(t.Context(), s)
		case strings.HasPrefix(name, "/foundation/database/applications/"):
			_, err = ReadDatabase(t.Context(), s, "appointments")
		case strings.HasPrefix(name, "/foundation/database/"):
			_, err = ReadCluster(t.Context(), s)
		default:
			a, _ := NewApplication("booking")
			_, err = a.Read(t.Context(), s)
		}
		if err == nil || !strings.Contains(err.Error(), name+" is missing") {
			t.Errorf("without %s: got error %v", name, err)
		}
	}
}

func TestEveryMissingParameterIsNamedAtOnce(t *testing.T) {
	s := account()
	delete(s.values, "/foundation/network/vpc/id")
	delete(s.values, "/foundation/network/subnets/app")
	s.values["/foundation/network/zones"] = "  "
	_, err := ReadNetwork(t.Context(), s)
	for _, want := range []string{
		"/foundation/network/vpc/id is missing", "/foundation/network/subnets/app is missing", "/foundation/network/zones is missing",
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got error %v, want %q", err, want)
		}
	}
}

func TestAListIsSplitOnItsCommas(t *testing.T) {
	s := account()
	s.values["/foundation/network/zones"] = "use2-az1, use2-az2 ,use2-az3"
	s.values["/foundation/network/subnets/app"] = "subnet-only"
	network, err := ReadNetwork(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"use2-az1", "use2-az2", "use2-az3"}; !reflect.DeepEqual(network.Zones, want) {
		t.Errorf("zones = %q, want %q", network.Zones, want)
	}
	if want := []string{"subnet-only"}; !reflect.DeepEqual(network.Subnets["app"], want) {
		t.Errorf("app subnets = %q, want %q", network.Subnets["app"], want)
	}
}

// An account can be without a front door or a cluster, and can list no such
// application or database. That is told apart from a parameter that is
// missing among others.
func TestWhatAnAccountDoesntHaveIsAbsent(t *testing.T) {
	ctx, s := t.Context(), &store{values: map[string]string{"/foundation/network/environment": "staging"}}
	a, _ := NewApplication("booking")
	for what, err := range map[string]error{
		"front door":  second(ReadFrontDoor(ctx, s)),
		"cluster":     second(ReadCluster(ctx, s)),
		"database":    second(ReadDatabase(ctx, s, "appointments")),
		"application": second(a.Read(ctx, s)),
	} {
		if !errors.Is(err, ErrAbsent) {
			t.Errorf("%s: got error %v, want ErrAbsent", what, err)
		}
	}
	if _, err := ReadNetwork(ctx, s); err == nil || errors.Is(err, ErrAbsent) {
		t.Errorf("a network with one parameter: got error %v, want what is missing", err)
	}
}

func second[T any](_ T, err error) error { return err }

func TestAStoreThatFailsIsAnErrorAndNotAbsence(t *testing.T) {
	s := &store{err: errors.New("access denied")}
	_, err := ReadFrontDoor(t.Context(), s)
	if err == nil || errors.Is(err, ErrAbsent) || !strings.Contains(err.Error(), "/foundation/ingress: access denied") {
		t.Errorf("got error %v", err)
	}
}

func TestAPortThatIsNoNumberIsRefused(t *testing.T) {
	s := account()
	s.values["/foundation/database/port"] = "postgres"
	if _, err := ReadCluster(t.Context(), s); err == nil || !strings.Contains(err.Error(), `port is "postgres", not a number`) {
		t.Errorf("got error %v", err)
	}
}

// A database's name becomes part of a path. One that isn't a database's
// name is refused before anything is asked for.
func TestADatabasesNameCantLeaveItsPath(t *testing.T) {
	for _, name := range []string{"", "../../applications/booking", "a/b", "Appointments", "a-b", "*"} {
		s := account()
		if _, err := ReadDatabase(t.Context(), s, name); err == nil || len(s.asked) != 0 {
			t.Errorf("%q: got error %v, and asked for %v", name, err, s.asked)
		}
	}
}
