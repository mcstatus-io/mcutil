package rcon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mcstatus-io/mcutil/v4/options"
)

var (
	// ErrNotConnected means the client attempted to send data but there was no connection to the server.
	ErrNotConnected = errors.New("rcon: not connected to the server")
	// ErrAlreadyLoggedIn means the RCON client was already logged in but a second login attempt was made.
	ErrAlreadyLoggedIn = errors.New("rcon: already successfully logged in")
	// ErrInvalidPassword means the password used in the RCON login was incorrect.
	ErrInvalidPassword = errors.New("rcon: incorrect password")
	// ErrNotAuthenticated means the client attempted to execute a command before a login was successful.
	ErrNotAuthenticated = errors.New("rcon: not authenticated with the server")
	// ErrConnectionClosed means the connection to the server ended before it responded to a command.
	ErrConnectionClosed = errors.New("rcon: connection closed before receiving a response")
	// ErrInvalidPacketLength means the server sent a packet length that is too small or too large.
	ErrInvalidPacketLength = errors.New("rcon: invalid packet length")
)

var (
	defaultOptions = options.RCON{
		Timeout: time.Second * 5,
	}
)

// Client is a client for interacting with RCON and contains multiple methods.
type Client struct {
	// Messages receives the responses to commands, and is closed once the connection ends.
	Messages chan string

	conn        net.Conn
	timeout     time.Duration
	closed      chan struct{}
	mutex       sync.Mutex
	authSuccess atomic.Bool
	requestID   atomic.Int32
}

// Dial connects to the server using the address provided and returns a new client.
func Dial(hostname string, port uint16, options ...options.RCON) (*Client, error) {
	opts := parseOptions(options...)

	conn, err := net.DialTimeout("tcp", net.JoinHostPort(hostname, strconv.Itoa(int(port))), opts.Timeout)

	if err != nil {
		return nil, err
	}

	return &Client{
		Messages: make(chan string),
		conn:     conn,
		timeout:  opts.Timeout,
		closed:   make(chan struct{}),
	}, nil
}

// Login communicates authentication with the server using the plaintext password.
func (r *Client) Login(password string) error {
	if !r.isConnected() {
		return ErrNotConnected
	}

	if r.authSuccess.Load() {
		return ErrAlreadyLoggedIn
	}

	requestID := r.nextRequestID()

	if err := r.conn.SetDeadline(time.Now().Add(r.timeout)); err != nil {
		return err
	}

	// Login request packet
	// https://wiki.vg/RCON#3:_Login
	if err := writePacket(r.conn, packet{RequestID: requestID, Type: packetTypeLogin, Payload: password}); err != nil {
		return err
	}

	// Login response packet
	// https://wiki.vg/RCON#3:_Login
	response, err := readPacket(r.conn)

	if err != nil {
		return err
	}

	if response.RequestID == -1 {
		return ErrInvalidPassword
	}

	if response.RequestID != requestID {
		return fmt.Errorf("rcon: received unexpected request ID (expected=%d, received=%d)", requestID, response.RequestID)
	}

	if response.Type != packetTypeLoginResponse {
		return fmt.Errorf("rcon: received unexpected packet type (expected=0x%02X, received=0x%02X)", packetTypeLoginResponse, response.Type)
	}

	// There is no limit on how long the connection can be used for after this
	if err := r.conn.SetDeadline(time.Time{}); err != nil {
		return err
	}

	r.mutex.Lock()

	defer r.mutex.Unlock()

	// The client could have been closed while it was logging in
	if !r.isConnected() {
		return ErrNotConnected
	}

	r.authSuccess.Store(true)

	go r.readMessages()

	return nil
}

// Run executes the command on the server but does not wait for a response.
func (r *Client) Run(command string) error {
	if !r.isConnected() {
		return ErrNotConnected
	}

	if !r.authSuccess.Load() {
		return ErrNotAuthenticated
	}

	// Command packet
	// https://wiki.vg/RCON#2:_Command
	return writePacket(r.conn, packet{RequestID: r.nextRequestID(), Type: packetTypeCommand, Payload: command})
}

// Execute runs the command on the server and attempts to wait for a response.
func (r *Client) Execute(ctx context.Context, command string) (string, error) {
	if !r.isConnected() {
		return "", ErrNotConnected
	}

	if !r.authSuccess.Load() {
		return "", ErrNotAuthenticated
	}

	if err := r.Run(command); err != nil {
		return "", err
	}

	select {
	case v, ok := <-r.Messages:
		if !ok {
			return "", ErrConnectionClosed
		}

		return v, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// Close closes the connection to the server.
func (r *Client) Close() error {
	r.mutex.Lock()

	defer r.mutex.Unlock()

	if !r.isConnected() {
		return nil
	}

	close(r.closed)

	// There is no goroutine that does this if the client never logged in
	if !r.authSuccess.Load() {
		close(r.Messages)
	}

	return r.conn.Close()
}

// isConnected returns whether the connection to the server has not ended yet.
func (r *Client) isConnected() bool {
	if r.conn == nil {
		return false
	}

	select {
	case <-r.closed:
		return false
	default:
		return true
	}
}

// readMessages reads the responses of the server until the connection ends.
func (r *Client) readMessages() {
	defer close(r.Messages)
	defer r.Close()

	for {
		if err := r.readMessage(); err != nil {
			return
		}
	}
}

func (r *Client) readMessage() error {
	// Command response packet
	// https://wiki.vg/RCON#0:_Command_response
	response, err := readPacket(r.conn)

	if err != nil {
		return err
	}

	if response.Type != packetTypeResponse {
		return fmt.Errorf("rcon: received unexpected packet type (expected=0x%02X, received=0x%02X)", packetTypeResponse, response.Type)
	}

	select {
	case r.Messages <- response.Payload:
		return nil
	case <-r.closed:
		return ErrNotConnected
	}
}

func (r *Client) nextRequestID() int32 {
	return r.requestID.Add(1) - 1
}

func parseOptions(opts ...options.RCON) options.RCON {
	if len(opts) < 1 {
		return defaultOptions
	}

	result := opts[0]
	result.Timeout = cmp.Or(result.Timeout, defaultOptions.Timeout)

	return result
}
