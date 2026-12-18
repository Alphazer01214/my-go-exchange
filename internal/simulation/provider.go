package simulation

import "context"

type Provider interface {
	Start(ctx context.Context) error
	Subscribe(ctx context.Context, symbol []string) error
	
}