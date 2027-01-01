package rcon

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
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
	conn        net.Conn
	timeout     time.Duration
	Messages    chan string
	runTrigger  chan bool
	authSuccess bool
	requestID   int32
}

// Dial connects to the server using the address provided and returns a new client.
func Dial(hostname string, port uint16, options ...options.RCON) (*Client, error) {
	opts := parseOptions(options...)

	conn, err := net.DialTimeout("tcp", net.JoinHostPort(hostname, strconv.Itoa(int(port))), opts.Timeout)

	if err != nil {
		return nil, err
	}

	return &Client{
		conn:        conn,
		timeout:     opts.Timeout,
		Messages:    make(chan string),
		runTrigger:  make(chan bool),
		authSuccess: false,
		requestID:   0,
	}, nil
}

// Login communicates authentication with the server using the plaintext password.
func (r *Client) Login(password string) error {
	if r.conn == nil {
		return ErrNotConnected
	}

	if r.authSuccess {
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

	r.authSuccess = true

	go (func() {
		for {
			err := r.readMessage()

			if err != nil {
				fmt.Println(err)

				if r.conn != nil {
					r.conn.Close()
					r.conn = nil
				}

				break
			}
		}
	})()

	return nil
}

// Run executes the command on the server but does not wait for a response.
func (r *Client) Run(command string) error {
	if r.conn == nil {
		return ErrNotConnected
	}

	if !r.authSuccess {
		return ErrNotAuthenticated
	}

	// Command packet
	// https://wiki.vg/RCON#2:_Command
	return writePacket(r.conn, packet{RequestID: r.nextRequestID(), Type: packetTypeCommand, Payload: command})
}

// Execute runs the command on the server and attempts to wait for a response.
func (r *Client) Execute(ctx context.Context, command string) (string, error) {
	if r.conn == nil {
		return "", ErrNotConnected
	}

	if !r.authSuccess {
		return "", ErrNotAuthenticated
	}

	if err := r.Run(command); err != nil {
		return "", err
	}

	for {
		select {
		case v := <-r.Messages:
			return v, nil
		case <-ctx.Done():
			return "", context.DeadlineExceeded
		}
	}
}

// Close closes the connection to the server.
func (r *Client) Close() error {
	r.authSuccess = false
	r.requestID = 0

	if r.conn != nil {
		if err := r.conn.Close(); err != nil {
			return err
		}
	}

	r.conn = nil

	return nil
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

	r.Messages <- response.Payload

	return nil
}

func (r *Client) nextRequestID() int32 {
	value := r.requestID

	r.requestID++

	return value
}

func parseOptions(opts ...options.RCON) options.RCON {
	if len(opts) < 1 {
		return defaultOptions
	}

	result := opts[0]
	result.Timeout = cmp.Or(result.Timeout, defaultOptions.Timeout)

	return result
}
