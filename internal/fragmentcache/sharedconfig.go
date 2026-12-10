package fragmentcache

import (
	"fmt"
	"net"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

// DefaultSharedReadTimeout is the proposed total foreground lookup budget,
// including every GET and body read in a future shared lookup chain.
const DefaultSharedReadTimeout = 250 * time.Millisecond

// SharedOptions contains only non-secret configuration. Read and upload
// authorities are independent; neither enables nor derives the other.
// A zero value preserves local operation. No SDK configuration is loaded here.
type SharedOptions struct {
	ReadBase     string        `json:"read_base,omitempty"`
	UploadBucket string        `json:"upload_bucket,omitempty"`
	UploadPrefix string        `json:"upload_prefix,omitempty"`
	UploadRegion string        `json:"upload_region,omitempty"`
	ReadTimeout  time.Duration `json:"read_timeout"`
}

var sharedBucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
var sharedPrefixPart = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
var sharedRegion = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)+$`)

// NormalizeSharedOptions is the single, I/O-free validation and normalization
// boundary, used by CLI parsing and direct managed-server callers. It is
// idempotent, including when reading runtime state written by an older binary.
// Format-owned digest keys will be appended by the reader/publisher, not here.
func NormalizeSharedOptions(value SharedOptions) (SharedOptions, error) {
	if value.ReadTimeout == 0 {
		value.ReadTimeout = DefaultSharedReadTimeout
	}
	if value.ReadTimeout < 0 {
		return SharedOptions{}, fmt.Errorf("shared-read-timeout must be positive")
	}
	if value.ReadBase != "" {
		u, err := url.Parse(value.ReadBase)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || strings.Contains(value.ReadBase, "#") {
			return SharedOptions{}, fmt.Errorf("shared-read-base must be a public HTTPS URL without credentials, query or fragment")
		}
		host := strings.ToLower(u.Hostname())
		if strings.ContainsAny(u.Path, "\\\x00\r\n") {
			return SharedOptions{}, fmt.Errorf("shared-read-base contains an unsafe path")
		}
		// A read base is an explicitly configured HTTPS namespace, not a
		// routability assertion. In particular, local TLS fixtures and private
		// operator endpoints use the same validation as any other origin.
		escapedPath := u.EscapedPath()
		lowerPath := strings.ToLower(escapedPath)
		if strings.Contains(lowerPath, "%2f") || strings.Contains(lowerPath, "%5c") {
			return SharedOptions{}, fmt.Errorf("shared-read-base contains an encoded path separator")
		}
		for _, part := range strings.Split(escapedPath, "/") {
			decoded, _ := url.PathUnescape(part) // url.Parse validated escaping.
			if (decoded == "." || decoded == "..") && decoded != part {
				return SharedOptions{}, fmt.Errorf("shared-read-base contains an encoded dot segment")
			}
		}
		u.Scheme, u.Host = "https", strings.ToLower(u.Host)
		u.Path = strings.TrimSuffix(path.Clean("/"+u.Path), "/") + "/"
		u.RawPath = ""
		if u.Port() == "443" {
			u.Host = host
			if strings.Contains(host, ":") {
				u.Host = "[" + host + "]"
			}
		}
		value.ReadBase = u.String()
	}
	if value.UploadBucket == "" {
		if value.UploadPrefix != "" || value.UploadRegion != "" {
			return SharedOptions{}, fmt.Errorf("shared-upload-bucket is required with an upload prefix or region")
		}
	} else if !sharedBucketName.MatchString(value.UploadBucket) || strings.Contains(value.UploadBucket, "..") || net.ParseIP(value.UploadBucket) != nil {
		return SharedOptions{}, fmt.Errorf("shared-upload-bucket must be an S3 bucket name")
	}
	if value.UploadRegion != "" && !sharedRegion.MatchString(value.UploadRegion) {
		return SharedOptions{}, fmt.Errorf("shared-upload-region must be an AWS region name")
	}
	if value.UploadPrefix != "" {
		value.UploadPrefix = strings.TrimRight(value.UploadPrefix, "/")
		if value.UploadPrefix == "" {
			return SharedOptions{}, fmt.Errorf("shared-upload-prefix must be a safe relative key prefix")
		}
		for _, part := range strings.Split(value.UploadPrefix, "/") {
			if part == "." || part == ".." || !sharedPrefixPart.MatchString(part) {
				return SharedOptions{}, fmt.Errorf("shared-upload-prefix must be a safe relative key prefix")
			}
		}
	}
	return value, nil
}
