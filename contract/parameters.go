package contract

import (
	"context"
	"errors"
	"fmt"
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
