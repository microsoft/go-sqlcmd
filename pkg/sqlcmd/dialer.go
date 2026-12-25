// Copyright (c) Microsoft Corporation.
// Licensed under the MIT license.

package sqlcmd

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
)

// proxyDialer implements mssql.HostDialer to allow specifying a server name
// for the TDS login packet that differs from the dial address. This enables
// tunneling connections through localhost while authenticating to the real server.
type proxyDialer struct {
	serverName string
	targetHost string
	targetPort string
	dialer     net.Dialer
}

func (d *proxyDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return d.dialer.DialContext(ctx, network, d.dialAddress(network, addr))
}

func (d *proxyDialer) HostName() string {
	return d.serverName
}

func (d *proxyDialer) dialAddress(network, addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}

	if d.targetHost != "" {
		host = d.targetHost
	}
	if d.targetPort != "" && isTCPNetwork(network) {
		port = d.targetPort
	}

	return net.JoinHostPort(host, port)
}

func isTCPNetwork(network string) bool {
	return strings.HasPrefix(network, "tcp")
}

// loginDialer keeps track of the connections it opens so that a login that takes too long can be aborted
type loginDialer struct {
	dialer  mssql.Dialer
	mu      sync.Mutex
	conns   []net.Conn
	aborted bool
}

// loginHostDialer is a loginDialer for a mssql.HostDialer. The driver checks for that interface
// to decide where the host name is resolved.
type loginHostDialer struct {
	*loginDialer
	hostName string
}

func (d *loginHostDialer) HostName() string {
	return d.hostName
}

// trackDialer wraps the dialer of the connector in a loginDialer
func trackDialer(c *mssql.Connector) *loginDialer {
	d := &loginDialer{dialer: c.Dialer}
	if d.dialer == nil {
		// same keep alive as the driver's default dialer
		d.dialer = &net.Dialer{KeepAlive: 30 * time.Second}
	}
	if h, ok := d.dialer.(mssql.HostDialer); ok {
		c.Dialer = &loginHostDialer{loginDialer: d, hostName: h.HostName()}
	} else {
		c.Dialer = d
	}
	return d
}

func (d *loginDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	conn, err := d.dialer.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.aborted {
		_ = conn.Close()
		return nil, net.ErrClosed
	}
	d.conns = append(d.conns, conn)
	return conn, nil
}

// abort closes every connection opened so far and any connection that is still being opened
func (d *loginDialer) abort() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.aborted = true
	for _, conn := range d.conns {
		_ = conn.Close()
	}
	d.conns = nil
}
