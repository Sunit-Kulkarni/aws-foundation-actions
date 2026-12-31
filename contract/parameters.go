package contract

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Store reads SSM parameters. This package names them and doesn't fetch
// them: whoever holds an AWS client gives it one of these.
type Store interface {
	// ByPath returns the value of every parameter below a path, by the
	// parameter's full name.
	ByPath(ctx context.Context, path string) (map[string]string, error)
}

// ErrAbsent says that an account has none of what was asked for: no
// parameter is under its path. An account can be without a front door or a
// database cluster, and an application can be one the account doesn't list.
var ErrAbsent = errors.New("the account publishes nothing there")

// Network is an account's network, as an application needs it.
type Network struct {
	// Environment is what the account is for, such as staging.
	Environment string
	VPC         string
	IPv4Range   string
	IPv6Range   string
	// Zones are the IDs of the Availability Zones in use. Each tier's
	// subnets are in the same order.
	Zones []string
	// Subnets and SecurityGroups are by tier.
	Subnets        map[string][]string
	SecurityGroups map[string]string
	// DatabaseSubnetGroup is the name Amazon RDS asks for.
	DatabaseSubnetGroup string
}

// ReadNetwork reads the network that the account publishes.
func ReadNetwork(ctx context.Context, store Store) (Network, error) {
	p, err := read(ctx, store, NetworkParameters)
	if err != nil {
		return Network{}, err
	}
	n := Network{
		Environment: p.value("environment"), VPC: p.value("vpc/id"),
		IPv4Range: p.value("vpc/ipv4-range"), IPv6Range: p.value("vpc/ipv6-range"),
		Zones: p.list("zones"), DatabaseSubnetGroup: p.value("database-subnet-group"),
		Subnets: map[string][]string{}, SecurityGroups: map[string]string{},
	}
	for _, tier := range []string{LoadBalancerTier, AppTier, DatabaseTier} {
		n.Subnets[tier] = p.list("subnets/" + tier)
		n.SecurityGroups[tier] = p.value("security-groups/" + tier)
	}
	return n, p.err()
}

// FrontDoor is the public way in that the applications of an account share.
type FrontDoor struct {
	// Listener is the ARN of the listener an application adds its rules to.
	Listener     string
	LoadBalancer string
	VPCOrigin    string
	Distribution string
	// DomainName is the public address of the CloudFront distribution.
	DomainName string
}

// ReadFrontDoor reads the front door that the account publishes. It
// returns ErrAbsent for an account without one.
func ReadFrontDoor(ctx context.Context, store Store) (FrontDoor, error) {
	p, err := read(ctx, store, IngressParameters)
	if err != nil {
		return FrontDoor{}, err
	}
	return FrontDoor{
		Listener: p.value("listener/arn"), LoadBalancer: p.value("load-balancer/arn"), VPCOrigin: p.value("vpc-origin/id"),
		Distribution: p.value("distribution/id"), DomainName: p.value("distribution/domain-name"),
	}, p.err()
}

// Cluster is the database cluster that the applications of an account put
// their databases in.
type Cluster struct {
	// Endpoint is for reading and writing, ReaderEndpoint for reading only.
	Endpoint, ReaderEndpoint string
	Port                     int
	// ID is the cluster's name, and ResourceID the ID an IAM policy names.
	ID, ResourceID string
	// MasterSecret is the ARN of the secret with the master login. It is
	// not for an application to use.
	MasterSecret string
	// Key is the ARN of the key that encrypts the cluster and the
	// applications' passwords.
	Key string
}

// ReadCluster reads the database cluster that the account publishes. It
// returns ErrAbsent for an account without one.
func ReadCluster(ctx context.Context, store Store) (Cluster, error) {
	p, err := read(ctx, store, DatabaseParameters)
	if err != nil {
		return Cluster{}, err
	}
	c := Cluster{
		Endpoint: p.value("endpoint"), ReaderEndpoint: p.value("reader-endpoint"),
		ID: p.value("cluster/id"), ResourceID: p.value("cluster/resource-id"),
		MasterSecret: p.value("master-secret/arn"), Key: p.value("kms-key/arn"),
	}
	if port := p.value("port"); port != "" {
		if c.Port, err = strconv.Atoi(port); err != nil {
			p.problems = append(p.problems, fmt.Errorf("%s/port is %q, not a number", DatabaseParameters, port))
		}
	}
	return c, p.err()
}

// Database is one database in the account's cluster, with its logins. Each
// secret is an ARN, and holds username and password.
type Database struct {
	Name string
	// Login reads and writes rows, and is what a running service signs in
	// with.
	Login, Secret string
	// MigrateLogin owns the database and changes its tables, and is what a
	// migration signs in with.
	MigrateLogin, MigrateSecret string
	// ReadLogin only reads rows, and is for people. An application's roles
	// can't read its secret.
	ReadLogin, ReadSecret string
}

// ReadDatabase reads one database as the account publishes it. It returns
// ErrAbsent for a database that the account's cluster doesn't list.
func ReadDatabase(ctx context.Context, store Store, name string) (Database, error) {
	if !databaseName.MatchString(name) {
		return Database{}, fmt.Errorf("database %q: use a lowercase letter, then lowercase letters, digits and underscores", name)
	}
	p, err := read(ctx, store, DatabaseParameters+"/applications/"+name)
	if err != nil {
		return Database{}, err
	}
	return Database{
		Name: p.value("database"), Login: p.value("login"), Secret: p.value("secret/arn"),
		MigrateLogin: p.value("migrate-login"), MigrateSecret: p.value("migrate-secret/arn"),
		ReadLogin: p.value("read-login"), ReadSecret: p.value("read-secret/arn"),
	}, p.err()
}

// Given is what the foundation made for an application.
type Given struct {
	// Roles are the roles' ARNs, by role: each of those Roles lists.
	Roles map[string]string
	// Registry is the address of the registry that holds the application's
	// images: the dual-stack one, which a task with IPv6 only needs.
	Registry string
}

// Read reads what the foundation made for the application. It returns
// ErrAbsent for an application that the account doesn't list.
func (a Application) Read(ctx context.Context, store Store) (Given, error) {
	p, err := read(ctx, store, a.Parameters())
	if err != nil {
		return Given{}, err
	}
	g := Given{Roles: map[string]string{}, Registry: p.value("images/registry")}
	for _, role := range roles {
		g.Roles[role] = p.value("roles/" + role + "/arn")
	}
	return g, p.err()
}

// parameters are the values below one path, and what was missing of them.
type parameters struct {
	path     string
	values   map[string]string
	problems []error
}

func read(ctx context.Context, store Store, path string) (*parameters, error) {
	values, err := store.ByPath(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("%s: %w", path, ErrAbsent)
	}
	return &parameters{path: path, values: values}, nil
}

// value returns a parameter that must be there, and notes one that isn't.
func (p *parameters) value(name string) string {
	v := strings.TrimSpace(p.values[p.path+"/"+name])
	if v == "" {
		p.problems = append(p.problems, fmt.Errorf("%s/%s is missing", p.path, name))
	}
	return v
}

// list returns a parameter whose value is a list, separated by commas.
func (p *parameters) list(name string) []string {
	v := p.value(name)
	if v == "" {
		return nil
	}
	items := strings.Split(v, ",")
	for i := range items {
		items[i] = strings.TrimSpace(items[i])
	}
	return items
}

func (p *parameters) err() error { return errors.Join(p.problems...) }
