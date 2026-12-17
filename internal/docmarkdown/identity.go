package docmarkdown

import (
	"crypto/sha256"
	"fmt"
	"github.com/twentyideas/changesaga/internal/store"
)

func DOMID(value string) string {
	digest := sha256.Sum256([]byte(value))
	return fmt.Sprintf("target-%s-%x", store.Slug(value), digest[:6])
}
