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
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/osscontainertools/kaniko/pkg/config"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

const uploadWindowProbeTimeout = 5 * time.Second

// ProbeUploadWindow returns how many bytes of a blob upload to repo the server
// accepts over HTTP/2 before it has to grant more. It sends the headers of an
// unauthenticated upload without a body, and counts what the server grants until
// it responds. An error means the window is unknown.
func ProbeUploadWindow(opts config.RegistryOptions, repo name.Repository) (int64, error) {
	if repo.Scheme() != "https" {
		return 0, errors.New("registry uses plain http")
	}
	if config.FF.DisableHTTP2 {
		return 0, errors.New("http/2 is disabled")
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
	for _, field := range []hpack.HeaderField{
		{Name: ":method", Value: http.MethodPatch},
		{Name: ":scheme", Value: target.Scheme},
		{Name: ":authority", Value: target.Host},
		{Name: ":path", Value: target.EscapedPath()},
		{Name: "content-length", Value: "104857600"},
	} {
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
	err = framer.WriteSettings()
	if err != nil {
		return 0, err
	}
	err = framer.WriteHeaders(http2.HeadersFrameParam{StreamID: 1, BlockFragment: headers.Bytes(), EndHeaders: true})
	if err != nil {
		return 0, err
	}

	// the protocol default, in effect unless the server's SETTINGS say otherwise
	initialWindow := int64(65535)
	var granted int64
	for {
		frame, err := framer.ReadFrame()
		if err != nil {
			return 0, err
		}
		switch frame := frame.(type) {
		case *http2.SettingsFrame:
			if frame.IsAck() {
				continue
			}
			value, ok := frame.Value(http2.SettingInitialWindowSize)
			if ok {
				initialWindow = int64(value)
			}
			err = framer.WriteSettingsAck()
			if err != nil {
				return 0, err
			}
		case *http2.WindowUpdateFrame:
			if frame.StreamID == 1 {
				granted += int64(frame.Increment)
			}
		case *http2.HeadersFrame:
			if frame.StreamID == 1 {
				return initialWindow + granted, nil
			}
		case *http2.RSTStreamFrame:
			return 0, fmt.Errorf("server reset the stream: %s", frame.ErrCode)
		case *http2.GoAwayFrame:
			return 0, fmt.Errorf("server closed the connection: %s", frame.ErrCode)
		}
	}
}
