package cli

import (
	"flag"
	"fmt"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// These flags belong only to serve/open, not the common query opening flags.
func registerSharedConfigFlags(flags *flag.FlagSet) *fragmentcache.SharedOptions {
	value := &fragmentcache.SharedOptions{}
	flags.StringVar(&value.ReadBase, "shared-read-base", "", "public HTTPS prepared-view base URL including project prefix")
	flags.StringVar(&value.UploadBucket, "shared-upload-bucket", "", "independent S3 upload bucket; AWS config is loaded only by background uploads")
	flags.StringVar(&value.UploadPrefix, "shared-upload-prefix", "", "safe relative S3 upload key prefix")
	flags.StringVar(&value.UploadRegion, "shared-upload-region", "", "S3 upload region; overrides standard AWS configuration")
	flags.DurationVar(&value.ReadTimeout, "shared-read-timeout", fragmentcache.DefaultSharedReadTimeout, "positive total foreground shared-read budget (proposed default 250ms)")
	return value
}

func effectiveSharedConfig(value fragmentcache.SharedOptions) (fragmentcache.SharedOptions, error) {
	if value.ReadTimeout <= 0 {
		return fragmentcache.SharedOptions{}, fmt.Errorf("shared-read-timeout must be positive")
	}
	return fragmentcache.NormalizeSharedOptions(value)
}

func sharedConfigArgs(value fragmentcache.SharedOptions) []string {
	args := []string{"--shared-read-timeout", value.ReadTimeout.String()}
	for _, option := range []struct{ flag, value string }{
		{"--shared-read-base", value.ReadBase},
		{"--shared-upload-bucket", value.UploadBucket},
		{"--shared-upload-prefix", value.UploadPrefix},
		{"--shared-upload-region", value.UploadRegion},
	} {
		if option.value != "" {
			args = append(args, option.flag, option.value)
		}
	}
	return args
}
