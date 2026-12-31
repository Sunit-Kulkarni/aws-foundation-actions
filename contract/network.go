package contract

import (
	"context"
)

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
