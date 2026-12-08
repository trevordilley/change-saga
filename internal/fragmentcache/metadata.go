package fragmentcache

import (
	"fmt"
	"strconv"
	"strings"
)

// HeaderName is a closed set of native read-response metadata. Cookies,
// authorization, redirects and mutation/control tokens have no representation.
type HeaderName string

const (
	HeaderTotal                    HeaderName = "X-Change-Saga-Total"
	HeaderReturned                 HeaderName = "X-Change-Saga-Returned"
	HeaderHasMore                  HeaderName = "X-Change-Saga-Has-More"
	HeaderNextCursor               HeaderName = "X-Change-Saga-Next-Cursor"
	HeaderVary                     HeaderName = "Vary"
	HeaderRetryAfter               HeaderName = "Retry-After"
	HeaderCacheControl             HeaderName = "Cache-Control"
	HeaderContentSecurityPolicy    HeaderName = "Content-Security-Policy"
	HeaderAccessControlAllowOrigin HeaderName = "Access-Control-Allow-Origin"
	HeaderContentTypeOptions       HeaderName = "X-Content-Type-Options"
)

// These are the finite native asset response values, shared with the live
// handlers. AuthoredContentPolicy is a sandbox requirement, not authorization
// to publish raw active content on a host that cannot apply this header.
const (
	CacheNoCache          = "no-cache"
	CacheNoStore          = "no-store"
	CacheImmutable        = "public, max-age=31536000, immutable"
	CacheFont             = "public, max-age=86400"
	AuthoredContentPolicy = "sandbox allow-scripts; default-src 'self' data: blob:; script-src 'self' 'unsafe-inline' blob:; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"
)

type Header struct {
	Name  HeaderName `json:"name"`
	Value string     `json:"value"`
}

// ValidateResponseMetadata bounds both the live result and durable descriptor.
// A loading/error response can be returned live but is never a success record.
func ValidateResponseMetadata(status int, headers []Header, completed bool) error {
	if status == 0 {
		status = 200
	}
	if status < 200 || status > 599 || (completed && (status >= 300 || status == 202)) {
		return fmt.Errorf("invalid surface completion status %d", status)
	}
	if len(headers) > 10 {
		return fmt.Errorf("too many surface headers")
	}
	seen := map[HeaderName]bool{}
	for _, h := range headers {
		if seen[h.Name] || len(h.Value) == 0 || len(h.Value) > 4096 || strings.ContainsAny(h.Value, "\r\n\x00") {
			return fmt.Errorf("invalid surface header %q", h.Name)
		}
		seen[h.Name] = true
		switch h.Name {
		case HeaderTotal, HeaderReturned, HeaderRetryAfter:
			n, err := strconv.Atoi(h.Value)
			if err != nil || n < 0 || strconv.Itoa(n) != h.Value || (completed && h.Name == HeaderRetryAfter) {
				return fmt.Errorf("invalid count/retry header")
			}
		case HeaderHasMore:
			if h.Value != "true" && h.Value != "false" {
				return fmt.Errorf("invalid has-more header")
			}
		case HeaderNextCursor:
		case HeaderCacheControl:
			switch h.Value {
			case CacheNoCache, CacheNoStore, CacheImmutable, CacheFont:
			default:
				return fmt.Errorf("invalid native cache policy")
			}
		case HeaderContentSecurityPolicy:
			if h.Value != AuthoredContentPolicy {
				return fmt.Errorf("invalid authored content policy")
			}
		case HeaderAccessControlAllowOrigin:
			if h.Value != "*" {
				return fmt.Errorf("invalid native font origin policy")
			}
		case HeaderContentTypeOptions:
			if h.Value != "nosniff" {
				return fmt.Errorf("invalid native content type policy")
			}
		case HeaderVary:
			for _, name := range strings.Split(h.Value, ", ") {
				switch name {
				case "HX-Request", "HX-Target", "HX-History-Restore-Request", "X-Saga-Shell":
				default:
					return fmt.Errorf("invalid representation vary header")
				}
			}
		default:
			return fmt.Errorf("unsupported surface header %q", h.Name)
		}
	}
	return nil
}
