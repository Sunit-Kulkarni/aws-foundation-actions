package contract

import (
	"context"
	"maps"
	"strings"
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
	"/foundation/applications/booking/namespace/arn":               "arn:namespace/ns-1",
}

func account() *store { return &store{values: maps.Clone(published)} }
