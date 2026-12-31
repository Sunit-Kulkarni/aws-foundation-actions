package contract

import (
	"context"
	"fmt"
	"strconv"
)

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
