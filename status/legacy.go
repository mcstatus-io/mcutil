package status

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/mcstatus-io/mcutil/v4/formatting"
	"github.com/mcstatus-io/mcutil/v4/internal/dialer"
	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/response"
	"github.com/mcstatus-io/mcutil/v4/util"
)

const (
	// minLegacyProtocolVersion is the protocol version of the first release of Minecraft 1.6.
	minLegacyProtocolVersion = 73
	// maxLegacyProtocolVersion is the largest protocol version that fits into a legacy ping.
	maxLegacyProtocolVersion = 127
)

var (
	defaultJavaStatusLegacyOptions = options.StatusLegacy{
		EnableSRV:         true,
		Timeout:           time.Second * 5,
		ReceiveLimitBytes: 1 << 20, // 1 Megabyte
	}
)

// Legacy retrieves the status of any Java Edition Minecraft server, but with reduced properties compared to Modern().
func Legacy(ctx context.Context, hostname string, port uint16, options ...options.StatusLegacy) (*response.StatusLegacy, error) {
	r := make(chan *response.StatusLegacy, 1)
	e := make(chan error, 1)

	go func() {
		defer recoverToError(e)

		result, err := getStatusLegacy(ctx, hostname, port, options...)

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

func getStatusLegacy(ctx context.Context, hostname string, port uint16, options ...options.StatusLegacy) (*response.StatusLegacy, error) {
	var (
		opts                                   = parseJavaStatusLegacyOptions(options...)
		connectionHostname                     = hostname
		connectionPort     uint16              = port
		srvRecord          *response.SRVRecord = nil
	)

	if opts.EnableSRV && port == util.DefaultJavaPort && net.ParseIP(connectionHostname) == nil {
		record, err := util.LookupSRVContext(ctx, hostname)

		if err == nil && record != nil {
			connectionHostname = record.Target
			connectionPort = record.Port

			srvRecord = &response.SRVRecord{
				Host: record.Target,
				Port: record.Port,
			}
		}
	}

	conn, err := dialer.New(opts.Dialer, opts.Timeout).DialContext(ctx, "tcp", net.JoinHostPort(connectionHostname, strconv.Itoa(int(connectionPort))))

	if err != nil {
		return nil, err
	}

	defer conn.Close()

	// Interrupt any read or write that is still in progress once the context is done
	stop := context.AfterFunc(ctx, func() { conn.Close() })

	defer stop()

	r := io.LimitReader(conn, opts.ReceiveLimitBytes)

	if err = conn.SetDeadline(time.Now().Add(opts.Timeout)); err != nil {
		return nil, err
	}

	if err = writeLegacyPing(conn, opts.ProtocolVersion, connectionHostname, connectionPort); err != nil {
		return nil, err
	}

	var (
		receiveStart time.Time = time.Now()
		latency      time.Duration
	)

	// Server to client packet
	// https://wiki.vg/Server_List_Ping#Server_to_client
	{
		// Packet Type - byte
		{
			var packetType byte

			if err := binary.Read(r, binary.BigEndian, &packetType); err != nil {
				return nil, err
			}

			if packetType != 0xFF {
				return nil, fmt.Errorf("status: received unexpected packet type (expected=0xFF, received=0x%02X)", packetType)
			}
		}

		latency = time.Since(receiveStart)

		var packetLength uint16

		// Length - uint16
		{
			if err = binary.Read(r, binary.BigEndian, &packetLength); err != nil {
				return nil, err
			}

			if packetLength < 2 {
				return nil, fmt.Errorf("status: received status response with no data (bytes=%d)", packetLength)
			}
		}

		var data []uint16

		// Packet Data
		{
			data = make([]uint16, packetLength)

			if err = binary.Read(r, binary.BigEndian, &data); err != nil {
				return nil, err
			}
		}

		result := string(utf16.Decode(data))

		// TODO clean up this code at some point, avoid using string functions

		if data[0] == 0x00A7 && data[1] == 0x0031 {
			// 1.4+ server

			split := strings.Split(result, "\x00")

			if len(split) < 6 {
				return nil, fmt.Errorf("status: not enough information received (expected=6, received=%d)", len(split))
			}

			protocolVersion, err := strconv.ParseInt(split[1], 10, 32)

			if err != nil {
				return nil, err
			}

			versionTree, err := formatting.Parse(split[2])

			if err != nil {
				return nil, err
			}

			motd, err := formatting.Parse(split[3])

			if err != nil {
				return nil, err
			}

			onlinePlayers, err := strconv.ParseInt(split[4], 10, 32)

			if err != nil {
				return nil, err
			}

			maxPlayers, err := strconv.ParseInt(split[5], 10, 32)

			if err != nil {
				return nil, err
			}

			return &response.StatusLegacy{
				Version: &response.Version{
					Name:     *versionTree,
					Protocol: protocolVersion,
				},
				Players: response.LegacyPlayers{
					Online: onlinePlayers,
					Max:    maxPlayers,
				},
				MOTD:      *motd,
				SRVRecord: srvRecord,
				Latency:   latency,
			}, nil
		}

		// < 1.4 server

		split := strings.Split(result, "\u00A7")

		if len(split) < 3 {
			return nil, fmt.Errorf("status: not enough information received (expected=3, received=%d)", len(split))
		}

		// The MOTD might contain formatting codes, so the players are always the last two values instead of the second
		// and third
		motd, err := formatting.Parse(strings.Join(split[:len(split)-2], "\u00A7"))

		if err != nil {
			return nil, err
		}

		onlinePlayers, err := strconv.ParseInt(split[len(split)-2], 10, 32)

		if err != nil {
			return nil, err
		}

		maxPlayers, err := strconv.ParseInt(split[len(split)-1], 10, 32)

		if err != nil {
			return nil, err
		}

		return &response.StatusLegacy{
			Version: nil,
			Players: response.LegacyPlayers{
				Online: onlinePlayers,
				Max:    maxPlayers,
			},
			MOTD:      *motd,
			SRVRecord: srvRecord,
			Latency:   latency,
		}, nil
	}
}

// writeLegacyPing writes the packets that request the status.
// https://wiki.vg/Server_List_Ping#Client_to_server
func writeLegacyPing(w io.Writer, protocolVersion int, hostname string, port uint16) error {
	buf := &bytes.Buffer{}

	// Packet type and payload - bytes
	if _, err := buf.Write([]byte{0xFE, 0x01}); err != nil {
		return err
	}

	// Servers on 1.6 wait for another packet with the details of the connection, and only respond without it after more
	// than a second. This is not sent by default, as some of the older servers do not respond at all if it is.
	if protocolVersion >= minLegacyProtocolVersion && protocolVersion <= maxLegacyProtocolVersion {
		// Packet type - byte
		if err := buf.WriteByte(0xFA); err != nil {
			return err
		}

		// Channel - string
		if err := writeLegacyString(buf, "MC|PingHost"); err != nil {
			return err
		}

		data := &bytes.Buffer{}

		// Protocol version - byte
		if err := data.WriteByte(byte(protocolVersion)); err != nil {
			return err
		}

		// Host - string
		if err := writeLegacyString(data, hostname); err != nil {
			return err
		}

		// Port - int32
		if err := binary.Write(data, binary.BigEndian, int32(port)); err != nil {
			return err
		}

		// Data length - uint16
		if err := binary.Write(buf, binary.BigEndian, uint16(data.Len())); err != nil {
			return err
		}

		if _, err := io.Copy(buf, data); err != nil {
			return err
		}
	}

	_, err := io.Copy(w, buf)

	return err
}

// writeLegacyString writes a string in the format of the protocol before 1.7, which is its length and then the text in
// UTF-16.
func writeLegacyString(w io.Writer, value string) error {
	data := utf16.Encode([]rune(value))

	if err := binary.Write(w, binary.BigEndian, uint16(len(data))); err != nil {
		return err
	}

	return binary.Write(w, binary.BigEndian, data)
}

func parseJavaStatusLegacyOptions(opts ...options.StatusLegacy) options.StatusLegacy {
	if len(opts) < 1 {
		return defaultJavaStatusLegacyOptions
	}

	result := opts[0]
	result.Timeout = cmp.Or(result.Timeout, defaultJavaStatusLegacyOptions.Timeout)
	result.ReceiveLimitBytes = cmp.Or(result.ReceiveLimitBytes, defaultJavaStatusLegacyOptions.ReceiveLimitBytes)

	return result
}
