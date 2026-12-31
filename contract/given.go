package contract

import (
	"context"
)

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
