package server

import (
	"net/http"

	"github.com/dmikalova/mklv-ui/ratelimit"
)

// limits are the per-IP request limits of mklv-ui: the project-standards
// limits, with the shared exempt paths, such as the static files, the
// favicon and the link preview image.
var limits = ratelimit.Config()

// limit puts h behind the per-IP request limits.
func limit(h http.Handler) http.Handler { return ratelimit.Wrap(h) }
