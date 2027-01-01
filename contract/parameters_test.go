package contract

import (
	"reflect"
	"strings"
	"testing"
)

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
	if want := (Given{Registry: "registry.example.com", Namespace: "arn:namespace/ns-1", Roles: map[string]string{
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
