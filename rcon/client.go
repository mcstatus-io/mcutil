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

// maxMessages is the amount of messages that are kept for when they are read later.
const maxMessages = 1024

// Client is a client for interacting with RCON and contains multiple methods.
type Client struct {
	// Messages receives the response to every command that is sent using Run(), and is closed once the connection
	// ends. Only the latest messages are kept if they are not read.
	Messages chan string

	conn        net.Conn
	timeout     time.Duration
	closed      chan struct{}
	authSuccess atomic.Bool
	requestID   atomic.Int32

	// mutex guards the commands, and is held while sending one or closing the connection.
	mutex    sync.Mutex
	commands *commandList
}

// Dial connects to the server using the address provided and returns a new client.
func Dial(hostname string, port uint16, options ...options.RCON) (*Client, error) {
	opts := parseOptions(options...)

	conn, err := net.DialTimeout("tcp", net.JoinHostPort(hostname, strconv.Itoa(int(port))), opts.Timeout)

	if err != nil {
		return nil, err
	}

	return &Client{
		Messages: make(chan string, maxMessages),
		conn:     conn,
		timeout:  opts.Timeout,
		closed:   make(chan struct{}),
		commands: &commandList{pending: make(map[int32]*command)},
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

	go r.readResponses()

	return nil
}

// Run executes the command on the server but does not wait for a response. If the server has yet to respond to another
// command, then this waits for that first.
func (r *Client) Run(command string) error {
	_, err := r.send(context.Background(), command, true)

	return err
}

// Execute runs the command on the server and attempts to wait for a response.
func (r *Client) Execute(ctx context.Context, command string) (string, error) {
	sent, err := r.send(ctx, command, false)

	if err != nil {
		return "", err
	}

	select {
	case <-sent.done:
	case <-r.closed:
	case <-ctx.Done():
	}

	// The response could have been received at the same time as any of the others
	select {
	case <-sent.done:
		return sent.response.String(), nil
	default:
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	return "", ErrConnectionClosed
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

// send sends the command once the server has responded to the previous one, as the server closes the connection if it
// receives multiple packets at a time. This only waits for the timeout, in case the server never responds.
func (r *Client) send(ctx context.Context, value string, isRun bool) (*command, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		sent, previous, err := r.trySend(value, isRun)

		if err != nil || sent != nil {
			return sent, err
		}

		select {
		case <-previous.done:
		case <-time.After(r.timeout):
			r.stopWaiting(previous)
		case <-r.closed:
		case <-ctx.Done():
		}
	}
}

// trySend sends the command, or returns the previous command if the server has yet to respond to it.
func (r *Client) trySend(value string, isRun bool) (sent *command, previous *command, err error) {
	r.mutex.Lock()

	defer r.mutex.Unlock()

	if !r.isConnected() {
		return nil, nil, ErrNotConnected
	}

	if !r.authSuccess.Load() {
		return nil, nil, ErrNotAuthenticated
	}

	if r.commands.latest != nil {
		return nil, r.commands.latest, nil
	}

	sent = &command{
		isRun:     isRun,
		requestID: r.nextRequestID(),
		done:      make(chan struct{}),
	}

	// Command packet
	// https://wiki.vg/RCON#2:_Command
	if err := r.write(packet{RequestID: sent.requestID, Type: packetTypeCommand, Payload: value}); err != nil {
		return nil, nil, err
	}

	r.commands.pending[sent.requestID] = sent
	r.commands.latest = sent

	return sent, nil, nil
}

// stopWaiting allows another command to be sent, even though the server has yet to respond to this one.
func (r *Client) stopWaiting(previous *command) {
	r.mutex.Lock()

	defer r.mutex.Unlock()

	if r.commands.latest == previous {
		r.commands.latest = nil
	}
}

// write writes a packet to the connection, which must not take any longer than the timeout.
func (r *Client) write(value packet) error {
	if err := r.conn.SetWriteDeadline(time.Now().Add(r.timeout)); err != nil {
		return err
	}

	return writePacket(r.conn, value)
}

// readResponses reads the responses of the server until the connection ends.
func (r *Client) readResponses() {
	defer close(r.Messages)
	defer r.Close()

	for {
		// Command response packet
		// https://wiki.vg/RCON#0:_Command_response
		response, err := readPacket(r.conn)

		if err != nil || response.Type != packetTypeResponse {
			return
		}

		finished, err := r.handleResponse(response)

		if err != nil {
			return
		}

		if finished != nil && finished.isRun {
			r.addMessage(finished.response.String())
		}
	}
}

// handleResponse adds the packet to the response of the command that it belongs to, and returns the command if that
// was the last one.
func (r *Client) handleResponse(response *packet) (*command, error) {
	r.mutex.Lock()

	defer r.mutex.Unlock()

	command, ok := r.commands.pending[response.RequestID]

	if !ok {
		return nil, nil
	}

	if response.RequestID == command.requestID {
		command.response.WriteString(response.Payload)

		// The server responds to this packet after everything else, which is the only way to tell that there are no
		// more packets in this response.
		// https://wiki.vg/RCON#Fragmentation
		if command.markerID == 0 && isPossiblySplit(response.Payload) {
			command.markerID = r.nextRequestID()
			r.commands.pending[command.markerID] = command

			return nil, r.write(packet{RequestID: command.markerID, Type: packetTypeMarker})
		}

		if command.markerID != 0 {
			return nil, nil
		}
	}

	delete(r.commands.pending, command.requestID)
	delete(r.commands.pending, command.markerID)

	if r.commands.latest == command {
		r.commands.latest = nil
	}

	close(command.done)

	return command, nil
}

// addMessage adds the response to the messages. The oldest message is dropped if there are too many that have not been
// read, as the responses to any other commands cannot be read while waiting for that.
func (r *Client) addMessage(response string) {
	for {
		select {
		case r.Messages <- response:
			return
		default:
		}

		select {
		case <-r.Messages:
		default:
		}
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
