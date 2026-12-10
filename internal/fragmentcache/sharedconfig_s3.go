package fragmentcache

import (
	"context"
	"errors"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var (
	ErrSharedUploadDisabled    = errors.New("shared upload is not configured")
	ErrSharedUploadContext     = errors.New("shared upload requires a cancellable background context")
	ErrSharedUploadConfig      = errors.New("load shared upload AWS configuration failed")
	ErrSharedUploadRegion      = errors.New("shared upload AWS region is missing or invalid; set shared-upload-region or standard AWS configuration")
	ErrSharedUploadCredentials = errors.New("resolve shared upload AWS credentials failed")
)

// NewBackgroundS3Client is reserved for the background upload worker. It must
// never be called by parsing, HTTP readiness, local hits or public HTTPS reads.
// Options are validated without I/O before configuration discovery. The caller
// owns cancellation and a separate background upload deadline.
// Construction here performs no S3 operation. Credentials and config are loaded
// through the standard SDK environment/profile chain, only on this explicit call.
func NewBackgroundS3Client(ctx context.Context, options SharedOptions) (*s3.Client, error) {
	return newBackgroundS3Client(ctx, options, config.LoadDefaultConfig)
}

type sharedConfigLoader func(context.Context, ...func(*config.LoadOptions) error) (aws.Config, error)

func newBackgroundS3Client(ctx context.Context, options SharedOptions, load sharedConfigLoader) (*s3.Client, error) {
	var err error
	options, err = NormalizeSharedOptions(options)
	if err != nil {
		return nil, err
	}
	if options.UploadBucket == "" {
		return nil, ErrSharedUploadDisabled
	}
	if ctx.Done() == nil {
		return nil, ErrSharedUploadContext
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var configOptions []func(*config.LoadOptions) error
	if options.UploadRegion != "" {
		configOptions = append(configOptions, config.WithRegion(options.UploadRegion))
	}
	cfg, err := load(ctx, configOptions...)
	if err != nil {
		return nil, sharedBackgroundError(ctx, ErrSharedUploadConfig)
	}
	if !sharedRegion.MatchString(cfg.Region) {
		return nil, ErrSharedUploadRegion
	}
	if cfg.Credentials == nil {
		return nil, ErrSharedUploadCredentials
	}
	credentials, err := cfg.Credentials.Retrieve(ctx)
	if err != nil || !credentials.HasKeys() {
		return nil, sharedBackgroundError(ctx, ErrSharedUploadCredentials)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s3.NewFromConfig(cfg), nil
}

// Provider errors can include credential_process output. Keep secrets out of
// errors/logs while still distinguishing cancellation, config, region and auth.
func sharedBackgroundError(ctx context.Context, fallback error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return fallback
}
