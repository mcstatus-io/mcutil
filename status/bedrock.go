package status

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/mcstatus-io/mcutil/v4/formatting"
	"github.com/mcstatus-io/mcutil/v4/internal/udp"
	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/response"
)

var (
	defaultBedrockStatusOptions = options.StatusBedrock{
		Timeout:           time.Second * 5,
		ClientGUID:        0,
		ReceiveLimitBytes: 1 << 20, // 1 Megabyte
	}
	bedrockMagic = []byte{0x00, 0xFF, 0xFF, 0x00, 0xFE, 0xFE, 0xFE, 0xFE, 0xFD, 0xFD, 0xFD, 0xFD, 0x12, 0x34, 0x56, 0x78}
)

// Bedrock retrieves the status of a Bedrock Edition Minecraft server.
func Bedrock(ctx context.Context, hostname string, port uint16, options ...options.StatusBedrock) (*response.StatusBedrock, error) {
	r := make(chan *response.StatusBedrock, 1)
	e := make(chan error, 1)

	go func() {
		defer recoverToError(e)

		result, err := getStatusBedrock(ctx, hostname, port, options...)

		if err != nil {
			e <- err
		} else if result != nil {
			r <- result
		}
	}()

	select {
	case <-ctx.Done():
		if v := ctx.Err(); v != nil {
			return nil, v
		}

		return nil, context.DeadlineExceeded
	case v := <-r:
		return v, nil
	case v := <-e:
		// The worker also fails when the context is done, but with a less useful error
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		return nil, v
	}
}

// unconnectedPong is the response to an unconnected ping.
type unconnectedPong struct {
	ServerGUID int64
	ServerID   string
	Latency    time.Duration
}

func getStatusBedrock(ctx context.Context, hostname string, port uint16, options ...options.StatusBedrock) (*response.StatusBedrock, error) {
	opts := parseBedrockStatusOptions(options...)

	server := udp.Server{
		Hostname: hostname,
		Port:     port,
		Timeout:  opts.Timeout,
		Dialer:   opts.Dialer,
	}

	pong, err := udp.Exchange(ctx, server, func(conn net.Conn) (*unconnectedPong, error) {
		return pingBedrock(conn, opts)
	})

	if err != nil {
		return nil, err
	}

	response := response.StatusBedrock{
		ServerGUID:      pong.ServerGUID,
		Edition:         nil,
		MOTD:            nil,
		ProtocolVersion: nil,
		Version:         nil,
		OnlinePlayers:   nil,
		MaxPlayers:      nil,
		ServerID:        nil,
		Gamemode:        nil,
		GamemodeID:      nil,
		PortIPv4:        nil,
		PortIPv6:        nil,
		Latency:         pong.Latency,
	}

	var motd string

	// Malformed values are left out, as the server is still online if it sends any
	for k, value := range splitServerID(pong.ServerID) {
		if len(strings.Trim(value, " ")) < 1 {
			continue
		}

		switch k {
		case 0:
			{
				response.Edition = new(value)

				break
			}
		case 1:
			{
				motd = value

				break
			}
		case 2:
			{
				if protocolVersion, err := strconv.ParseInt(value, 10, 64); err == nil {
					response.ProtocolVersion = &protocolVersion
				}

				break
			}
		case 3:
			{
				response.Version = new(value)

				break
			}
		case 4:
			{
				if onlinePlayers, err := strconv.ParseInt(value, 10, 64); err == nil {
					response.OnlinePlayers = &onlinePlayers
				}

				break
			}
		case 5:
			{
				if maxPlayers, err := strconv.ParseInt(value, 10, 64); err == nil {
					response.MaxPlayers = &maxPlayers
				}

				break
			}
		case 6:
			{
				response.ServerID = new(value)

				break
			}
		case 7:
			{
				motd += "\n" + value

				break
			}
		case 8:
			{
				response.Gamemode = new(value)

				break
			}
		case 9:
			{
				if gamemodeID, err := strconv.ParseInt(value, 10, 64); err == nil {
					response.GamemodeID = &gamemodeID
				}

				break
			}
		case 10:
			{
				if portIPv4, err := strconv.ParseUint(value, 10, 16); err == nil {
					response.PortIPv4 = new(uint16(portIPv4))
				}

				break
			}
		case 11:
			{
				if portIPv6, err := strconv.ParseUint(value, 10, 16); err == nil {
					response.PortIPv6 = new(uint16(portIPv6))
				}

				break
			}
		}
	}

	if len(motd) > 0 {
		parsedMOTD, err := formatting.ParseBedrock(motd)

		if err != nil {
			return nil, err
		}

		response.MOTD = parsedMOTD
	}

	return &response, nil
}

// pingBedrock sends an unconnected ping and returns the response of the server.
func pingBedrock(conn net.Conn, opts options.StatusBedrock) (*unconnectedPong, error) {
	// Unconnected ping packet
	// https://wiki.vg/Raknet_Protocol#Unconnected_Ping
	{
		buf := &bytes.Buffer{}

		// Packet ID - byte
		if err := buf.WriteByte(0x01); err != nil {
			return nil, err
		}

		// Time - int64
		if err := binary.Write(buf, binary.BigEndian, time.Now().UnixMilli()); err != nil {
			return nil, err
		}

		// Magic - bytes
		if _, err := buf.Write(bedrockMagic); err != nil {
			return nil, err
		}

		// Client GUID - int64
		if err := binary.Write(buf, binary.BigEndian, opts.ClientGUID); err != nil {
			return nil, err
		}

		if _, err := io.Copy(conn, buf); err != nil {
			return nil, err
		}
	}

	receiveStart := time.Now()

	r, err := udp.ReadDatagram(conn, opts.ReceiveLimitBytes)

	if err != nil {
		return nil, err
	}

	result := &unconnectedPong{
		Latency: time.Since(receiveStart),
	}

	// Unconnected pong packet
	// https://wiki.vg/Raknet_Protocol#Unconnected_Pong
	{
		// Type - byte
		{
			var packetType byte

			if err := binary.Read(r, binary.BigEndian, &packetType); err != nil {
				return nil, err
			}

			if packetType != 0x1C {
				return nil, fmt.Errorf("statusbedrock: received unexpected packet type (expected=0x1C, received=0x%02X)", packetType)
			}
		}

		// Time - int64
		{
			var time int64

			if err := binary.Read(r, binary.BigEndian, &time); err != nil {
				return nil, err
			}
		}

		// Server GUID - int64
		{
			if err := binary.Read(r, binary.BigEndian, &result.ServerGUID); err != nil {
				return nil, err
			}
		}

		// Magic - bytes
		{
			data := make([]byte, 16)

			if _, err := io.ReadFull(r, data); err != nil {
				return nil, err
			}
		}

		// Server ID - string
		{
			var length uint16

			if err := binary.Read(r, binary.BigEndian, &length); err != nil {
				return nil, err
			}

			// Some servers declare a longer length than what they send
			data, err := io.ReadAll(io.LimitReader(r, int64(length)))

			if err != nil {
				return nil, err
			}

			result.ServerID = string(data)
		}
	}

	return result, nil
}

// splitServerID splits the server ID into its values, which are separated by semicolons. A semicolon that is a part of
// a value is escaped with a backslash.
func splitServerID(serverID string) []string {
	var (
		result []string
		value  strings.Builder
	)

	for i := 0; i < len(serverID); i++ {
		switch {
		case strings.HasPrefix(serverID[i:], `\;`):
			{
				value.WriteByte(';')

				i++

				break
			}
		case serverID[i] == ';':
			{
				result = append(result, value.String())

				value.Reset()

				break
			}
		default:
			{
				value.WriteByte(serverID[i])

				break
			}
		}
	}

	return append(result, value.String())
}

func parseBedrockStatusOptions(opts ...options.StatusBedrock) options.StatusBedrock {
	if len(opts) < 1 {
		options := options.StatusBedrock(defaultBedrockStatusOptions)
		options.ClientGUID = rand.Int63()

		return options
	}

	result := opts[0]
	result.Timeout = cmp.Or(result.Timeout, defaultBedrockStatusOptions.Timeout)
	result.ReceiveLimitBytes = cmp.Or(result.ReceiveLimitBytes, defaultBedrockStatusOptions.ReceiveLimitBytes)

	return result
}
