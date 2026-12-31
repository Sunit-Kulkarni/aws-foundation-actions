package workload

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// TrySecret makes one of the application's own secrets, gives it a value
// that is no secret, and deletes it at once, without the days Secrets
// Manager otherwise keeps a deleted secret.
func (w Workload) TrySecret(ctx context.Context) (Outcome, error) {
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	name, err := w.App.Secret("try-" + own)
	if err != nil {
		return Outcome{}, err
	}
	return try(ctx, "secret "+name,
		step{what: "make it", do: func(ctx context.Context) error {
			_, err := w.Secrets.CreateSecret(ctx, &secretsmanager.CreateSecretInput{
				Name: &name, Description: aws.String("A trial of what the application's role may do. Safe to delete."),
			})
			return err
		}, undo: func(ctx context.Context) error {
			_, err := w.Secrets.DeleteSecret(ctx, &secretsmanager.DeleteSecretInput{SecretId: &name, ForceDeleteWithoutRecovery: aws.Bool(true)})
			return err
		}},
		step{what: "give it a value", do: func(ctx context.Context) error {
			_, err := w.Secrets.PutSecretValue(ctx, &secretsmanager.PutSecretValueInput{SecretId: &name, SecretString: aws.String("not a secret")})
			return err
		}},
	)
}
