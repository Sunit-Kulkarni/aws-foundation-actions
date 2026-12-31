package workload

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// TrySecurityGroup makes a security group in the VPC with the
// application's tag, lets its own members reach each other on one port,
// and deletes it. The tag is put on as the group is made: without it the
// application's role can neither make a group nor change one.
func (w Workload) TrySecurityGroup(ctx context.Context, vpc string) (Outcome, error) {
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	name := w.App.Name() + "-try-" + own
	var id *string
	return try(ctx, "security group "+name,
		step{what: "make it", do: func(ctx context.Context) error {
			made, err := w.EC2.CreateSecurityGroup(ctx, &ec2.CreateSecurityGroupInput{
				GroupName: &name, VpcId: &vpc,
				Description: aws.String("A trial of what the application's role may do. Safe to delete."),
				TagSpecifications: []ec2types.TagSpecification{{
					ResourceType: ec2types.ResourceTypeSecurityGroup,
					Tags: []ec2types.Tag{
						{Key: aws.String("Name"), Value: &name},
						{Key: aws.String(contract.ApplicationTag), Value: aws.String(w.App.Name())},
					},
				}},
			})
			if err != nil {
				return err
			}
			id = made.GroupId
			return nil
		}, undo: func(ctx context.Context) error {
			_, err := w.EC2.DeleteSecurityGroup(ctx, &ec2.DeleteSecurityGroupInput{GroupId: id})
			return err
		}},
		step{what: "let its own members in", do: func(ctx context.Context) error {
			_, err := w.EC2.AuthorizeSecurityGroupIngress(ctx, &ec2.AuthorizeSecurityGroupIngressInput{
				GroupId: id,
				IpPermissions: []ec2types.IpPermission{{
					IpProtocol: aws.String("tcp"), FromPort: aws.Int32(8080), ToPort: aws.Int32(8080),
					UserIdGroupPairs: []ec2types.UserIdGroupPair{{GroupId: id}},
				}},
			})
			return err
		}},
	)
}
