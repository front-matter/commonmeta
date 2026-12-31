package ioutils

import (
	"errors"
	"net/http"
)

// ErrNoNetwork is returned for requests after [DisableNetwork].
var ErrNoNetwork = errors.New("network access is disabled")

type noNetwork struct{}

// RoundTrip refuses the request.
func (noNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, ErrNoNetwork
}

// DisableNetwork makes all requests with the default HTTP transport fail with
// [ErrNoNetwork]. It is meant for command-line use and can't be undone.
func DisableNetwork() {
	http.DefaultTransport = noNetwork{}
	http.DefaultClient.Transport = noNetwork{}
}
