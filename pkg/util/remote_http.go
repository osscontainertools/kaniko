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
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"syscall"
	"time"
)

var ec2IPv6IMDS = netip.MustParsePrefix("fd00:ec2::/32")

// SafeHTTPClient returns an HTTP client whose dialer refuses connections to
// loopback, link-local, unspecified and EC2 IPv6 metadata addresses.
// Proxies are disabled so HTTP_PROXY/HTTPS_PROXY cannot bypass the dialer check.
var SafeHTTPClient = sync.OnceValue(func() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("parsing remote address %q: %w", address, err)
			}
			addr, err := netip.ParseAddr(host)
			if err != nil {
				return fmt.Errorf("parsing remote IP %q: %w", host, err)
			}
			addr = addr.Unmap().WithZone("")
			if addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsUnspecified() || ec2IPv6IMDS.Contains(addr) {
				return fmt.Errorf("refusing connection to blocked address %s", addr)
			}
			return nil
		},
	}
	tr.DialContext = dialer.DialContext
	return &http.Client{Transport: tr}
})
