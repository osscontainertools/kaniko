/*
Copyright 2026 OSS Container Tools

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package util

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/osscontainertools/kaniko/pkg/config"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

// MinUploadWindow is the window below which HTTP/2 is too slow to push over.
const MinUploadWindow = 1 << 20

const uploadWindowProbeTimeout = 5 * time.Second

// authorizationCapture records what an authenticated transport would send as
// Authorization to target, without sending the request.
type authorizationCapture struct {
	next   http.RoundTripper
	target *url.URL
	value  string
}

func (c *authorizationCapture) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodPatch && r.URL.Path == c.target.Path {
		c.value = r.Header.Get("Authorization")
		return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
	}
	return c.next.RoundTrip(r)
}

// uploadAuthorization returns the Authorization header of a push to repo, or
// an empty string if the registry takes pushes without one.
func uploadAuthorization(ctx context.Context, opts config.RegistryOptions, repo name.Repository, keychain authn.Keychain, target *url.URL) (string, error) {
	auth, err := authn.Resolve(ctx, keychain, repo)
	if err != nil {
		return "", err
	}
	rt, err := MakeTransport(opts, repo.RegistryStr())
	if err != nil {
		return "", err
	}
	capture := &authorizationCapture{next: rt, target: target}
	authenticated, err := transport.NewWithContext(ctx, repo.Registry, auth, capture, []string{repo.Scope(transport.PushScope)})
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPatch, target.String(), nil)
	if err != nil {
		return "", err
	}
	response, err := authenticated.RoundTrip(request)
	if err != nil {
		return "", err
	}
	return capture.value, response.Body.Close()
}

// ProbeUploadWindow measures the HTTP/2 upload window of repo's registry. The
// server grants it before receiving a body, so upload headers are enough. They
// are authenticated, a proxy that rejects them grants no window.
func ProbeUploadWindow(opts config.RegistryOptions, repo name.Repository, keychain authn.Keychain) (int64, error) {
	if repo.Scheme() != "https" {
		return 0, errors.New("registry uses plain http")
	}
	tr, err := makeTransport(opts, repo.RegistryStr())
	if err != nil {
		return 0, err
	}
	target := &url.URL{
		Scheme: "https",
		Host:   repo.RegistryStr(),
		Path:   "/v2/" + repo.RepositoryStr() + "/blobs/uploads/00000000-0000-0000-0000-000000000000",
	}
	if tr.Proxy != nil {
		proxy, err := tr.Proxy(&http.Request{URL: target})
		if err != nil {
			return 0, err
		}
		if proxy != nil {
			return 0, errors.New("registry is reached through a proxy")
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), uploadWindowProbeTimeout)
	defer cancel()
	authorization, err := uploadAuthorization(ctx, opts, repo, keychain, target)
	if err != nil {
		return 0, err
	}
	port := target.Port()
	if port == "" {
		port = "443"
	}
	rawConn, err := tr.DialContext(ctx, "tcp", net.JoinHostPort(target.Hostname(), port))
	if err != nil {
		return 0, err
	}
	defer rawConn.Close()
	deadline, _ := ctx.Deadline()
	err = rawConn.SetDeadline(deadline)
	if err != nil {
		return 0, err
	}

	tlsConfig := &tls.Config{}
	if tr.TLSClientConfig != nil {
		tlsConfig = tr.TLSClientConfig.Clone()
	}
	tlsConfig.NextProtos = []string{http2.NextProtoTLS}
	tlsConfig.ServerName = target.Hostname()
	conn := tls.Client(rawConn, tlsConfig)
	err = conn.HandshakeContext(ctx)
	if err != nil {
		return 0, err
	}
	if conn.ConnectionState().NegotiatedProtocol != http2.NextProtoTLS {
		return 0, errors.New("server does not speak http/2")
	}

	var headers bytes.Buffer
	encoder := hpack.NewEncoder(&headers)
	fields := []hpack.HeaderField{
		{Name: ":method", Value: http.MethodPatch},
		{Name: ":scheme", Value: target.Scheme},
		{Name: ":authority", Value: target.Host},
		{Name: ":path", Value: target.EscapedPath()},
		{Name: "content-length", Value: "104857600"},
	}
	if authorization != "" {
		fields = append(fields, hpack.HeaderField{Name: "authorization", Value: authorization, Sensitive: true})
	}
	for _, field := range fields {
		err = encoder.WriteField(field)
		if err != nil {
			return 0, err
		}
	}
	_, err = io.WriteString(conn, http2.ClientPreface)
	if err != nil {
		return 0, err
	}
	framer := http2.NewFramer(conn, conn)
	framer.ReadMetaHeaders = hpack.NewDecoder(4096, nil)
	err = framer.WriteSettings()
	if err != nil {
		return 0, err
	}
	err = framer.WriteHeaders(http2.HeadersFrameParam{StreamID: 1, BlockFragment: headers.Bytes(), EndHeaders: true})
	if err != nil {
		return 0, err
	}

	initialWindow := int64(65535)
	var granted int64
	connectionWindow := int64(65535)
	var settingsReceived bool
	for {
		// an upload is held back by the smaller of the stream and connection windows
		window := min(initialWindow+granted, connectionWindow)
		// the window only grows, so there is no need to wait for a response
		if settingsReceived && window >= MinUploadWindow {
			return window, nil
		}
		frame, err := framer.ReadFrame()
		// a server that waits for the body never answers
		if settingsReceived && errors.Is(err, os.ErrDeadlineExceeded) {
			return window, nil
		}
		if err != nil {
			return 0, err
		}
		switch frame := frame.(type) {
		case *http2.SettingsFrame:
			if frame.IsAck() {
				continue
			}
			settingsReceived = true
			value, ok := frame.Value(http2.SettingInitialWindowSize)
			if ok {
				initialWindow = int64(value)
			}
			err = framer.WriteSettingsAck()
			if err != nil {
				return 0, err
			}
		case *http2.WindowUpdateFrame:
			switch frame.StreamID {
			case 0:
				connectionWindow += int64(frame.Increment)
			case 1:
				granted += int64(frame.Increment)
			}
		case *http2.MetaHeadersFrame:
			if frame.StreamID != 1 {
				continue
			}
			status := frame.PseudoValue("status")
			if status == "401" || status == "403" {
				return 0, fmt.Errorf("server rejected the upload with status %s", status)
			}
			return window, nil
		case *http2.RSTStreamFrame:
			return 0, fmt.Errorf("server reset the stream: %s", frame.ErrCode)
		case *http2.GoAwayFrame:
			return 0, fmt.Errorf("server closed the connection: %s", frame.ErrCode)
		}
	}
}
