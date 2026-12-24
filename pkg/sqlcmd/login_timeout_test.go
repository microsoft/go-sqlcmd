// Copyright (c) Microsoft Corporation.
// Licensed under the MIT license.

package sqlcmd

import (
	"bytes"
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoginTimeoutAppliesWhenServerNeverAnswers(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	stop := make(chan struct{})
	defer close(stop)
	defer func() { _ = listener.Close() }()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		// keep the connection open without sending anything
		<-stop
		_ = conn.Close()
	}()

	s := New(nil, "", InitializeVariables(false))
	buf := &memoryBuffer{buf: new(bytes.Buffer)}
	s.SetOutput(buf)
	done := make(chan error, 1)
	go func() {
		done <- s.ConnectDb(&ConnectSettings{
			ServerName:          fmt.Sprintf("tcp:127.0.0.1,%d", listener.Addr().(*net.TCPAddr).Port),
			UserName:            "someuser",
			Password:            "placeholder",
			LoginTimeoutSeconds: 1,
		}, true)
	}()
	select {
	case err := <-done:
		assert.EqualError(t, err, "Timeout expired")
		assert.Contains(t, buf.buf.String(), "Timeout expired")
	case <-time.After(10 * time.Second):
		t.Fatal("ConnectDb is still waiting after 10 seconds with a login timeout of 1 second")
	}
}

// slowConnector returns conn and err after release is closed
type slowConnector struct {
	release chan struct{}
	conn    driver.Conn
	err     error
}

func (c *slowConnector) Connect(context.Context) (driver.Conn, error) {
	<-c.release
	return c.conn, c.err
}

func (c *slowConnector) Driver() driver.Driver { return nil }

type closeTrackingConn struct {
	closed chan struct{}
}

func (c *closeTrackingConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}
func (c *closeTrackingConn) Begin() (driver.Tx, error) { return nil, errors.New("not implemented") }
func (c *closeTrackingConn) Close() error {
	close(c.closed)
	return nil
}

func TestOpenConnectionClosesConnectionThatArrivesLate(t *testing.T) {
	conn := &closeTrackingConn{closed: make(chan struct{})}
	connector := &slowConnector{release: make(chan struct{}), conn: conn}
	db, err := openConnection(connector, time.Millisecond)
	assert.Nil(t, db)
	assert.Error(t, err)

	close(connector.release)
	select {
	case <-conn.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the late connection was not closed")
	}
}

func TestOpenConnectionKeepsDriverError(t *testing.T) {
	driverErr := errors.New("unable to open tcp connection")
	for _, timeout := range []time.Duration{0, time.Second} {
		connector := &slowConnector{release: make(chan struct{}), err: driverErr}
		// the driver gives up when its dial timeout expires, at the same moment as the login timeout
		time.AfterFunc(timeout, func() { close(connector.release) })
		_, err := openConnection(connector, timeout)
		assert.ErrorIs(t, err, driverErr, "timeout %v", timeout)
	}
}
