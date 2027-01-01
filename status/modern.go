package status

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"strconv"
	"time"

	"github.com/mcstatus-io/mcutil/v4/formatting"
	"github.com/mcstatus-io/mcutil/v4/options"
	"github.com/mcstatus-io/mcutil/v4/proto"
	"github.com/mcstatus-io/mcutil/v4/response"
	"github.com/mcstatus-io/mcutil/v4/util"
)

var defaultJavaStatusOptions = options.StatusModern{
	EnableSRV:         true,
	Timeout:           time.Second * 5,
	ProtocolVersion:   -1,
	ReceiveLimitBytes: 1 << 20, // 1 Megabyte
	Ping:              true,
	Debug:             false,
}

type rawJavaStatus struct {
	Version struct {
		Name     string `json:"name"`
		Protocol int64  `json:"protocol"`
	} `json:"version"`
	Players struct {
		Max    json.RawMessage `json:"max"`
		Online json.RawMessage `json:"online"`
		Sample []struct {
			ID   any    `json:"id"`
			Name string `json:"name"`
		} `json:"sample"`
	} `json:"players"`
	Description any     `json:"description"`
	Favicon     *string `json:"favicon"`
	ModInfo     struct {
		List []struct {
			ID      string `json:"modid"`
			Version string `json:"version"`
		} `json:"modList"`
		Type string `json:"type"`
	} `json:"modinfo"`
	ForgeData struct {
		Channels []struct {
			Required bool   `json:"required"`
			Res      string `json:"res"`
			Version  string `json:"version"`
		} `json:"channels"`
		FMLNetworkVersion int `json:"fmlNetworkVersion"`
		Mods              []struct {
			ID      string `json:"modId"`
			Version string `json:"modmarker"`
		} `json:"mods"`
	} `json:"forgeData"`
}

// Modern retrieves the status of any 1.7+ Minecraft server.
func Modern(ctx context.Context, hostname string, port uint16, options ...options.StatusModern) (*response.StatusModern, error) {
	r := make(chan *response.StatusModern, 1)
	e := make(chan error, 1)

	go func() {
		defer recoverToError(e)

		result, err := getStatusModern(ctx, hostname, port, options...)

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

func getStatusModern(ctx context.Context, hostname string, port uint16, options ...options.StatusModern) (*response.StatusModern, error) {
	var (
		opts                                   = parseJavaStatusOptions(options...)
		connectionHostname string              = hostname
		connectionPort     uint16              = port
		srvRecord          *response.SRVRecord = nil
		rawResponse        rawJavaStatus       = rawJavaStatus{}
		latency            time.Duration       = 0
		receiveStart       time.Time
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

			if opts.Debug {
				log.Printf("Found an SRV record (host=%s, port=%d)", record.Target, record.Port)
			}
		} else if opts.Debug {
			log.Println("Could not find an SRV record for this host")
		}
	}

	dialer := &net.Dialer{Timeout: opts.Timeout}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(connectionHostname, strconv.Itoa(int(connectionPort))))

	if err != nil {
		return nil, err
	}

	if opts.Debug {
		log.Printf("Successfully connected to %s:%d\n", connectionHostname, connectionPort)
	}

	defer conn.Close()

	// Interrupt any read or write that is still in progress once the context is done
	stop := context.AfterFunc(ctx, func() { conn.Close() })

	defer stop()

	r := io.LimitReader(conn, opts.ReceiveLimitBytes)

	// This happens before the deadline is set, as a slow DNS server would otherwise use up the time that the server
	// has to respond.
	handshakeHostname := lookupHandshakeHostname(ctx, connectionHostname, opts.Timeout/4)

	deadline := time.Now().Add(opts.Timeout)

	if err = conn.SetDeadline(deadline); err != nil {
		return nil, err
	}

	if err = writeJavaStatusHandshakePacket(conn, int32(opts.ProtocolVersion), handshakeHostname, connectionPort); err != nil {
		return nil, err
	}

	if opts.Debug {
		log.Printf("[S <- C] Wrote handshake packet (proto=%d, host=%s, port=%d, next_state=0)\n", opts.ProtocolVersion, handshakeHostname, connectionPort)
	}

	if err = writeJavaStatusStatusRequestPacket(conn); err != nil {
		return nil, err
	}

	if opts.Debug {
		log.Println("[S <- C] Wrote status request packet")
	}

	receiveStart = time.Now()

	if err = readJavaStatusStatusResponsePacket(r, &rawResponse); err != nil {
		return nil, err
	}

	latency = time.Since(receiveStart)

	if opts.Debug {
		log.Println("[S -> C] Read status response packet")
	}

	if opts.Ping {
		// The status is valid even if the server never responds to the ping, so this has to leave some time to return it
		if err = conn.SetDeadline(time.Now().Add(time.Until(deadline) / 2)); err != nil {
			return nil, err
		}

		if pingLatency, err := pingJavaStatus(conn, r, opts); err == nil {
			latency = pingLatency
		} else if opts.Debug {
			log.Printf("Could not ping the server: %v\n", err)
		}
	}

	return formatJavaStatusResponse(ctx, rawResponse, srvRecord, latency)
}

// pingJavaStatus returns the time that the server takes to respond to a ping.
func pingJavaStatus(w io.Writer, r io.Reader, opts options.StatusModern) (time.Duration, error) {
	payload := rand.Int63()

	if err := writeJavaStatusPingPacket(w, payload); err != nil {
		return 0, err
	}

	if opts.Debug {
		log.Printf("[S <- C] Wrote ping packet (payload=%d)\n", payload)
	}

	receiveStart := time.Now()

	if err := readJavaStatusPongPacket(r, payload); err != nil {
		return 0, err
	}

	if opts.Debug {
		log.Printf("[S -> C] Read ping packet (payload=%d)\n", payload)
	}

	return time.Since(receiveStart), nil
}

func parseJavaStatusOptions(opts ...options.StatusModern) options.StatusModern {
	if len(opts) < 1 {
		return defaultJavaStatusOptions
	}

	result := opts[0]
	result.Timeout = cmp.Or(result.Timeout, defaultJavaStatusOptions.Timeout)
	result.ReceiveLimitBytes = cmp.Or(result.ReceiveLimitBytes, defaultJavaStatusOptions.ReceiveLimitBytes)

	return result
}

// https://wiki.vg/Server_List_Ping#Handshake
func writeJavaStatusHandshakePacket(w io.Writer, protocolVersion int32, hostname string, port uint16) error {
	buf := &bytes.Buffer{}

	// Packet ID - varint
	if err := proto.WriteVarInt(0x00, buf); err != nil {
		return err
	}

	// Protocol version - varint
	if err := proto.WriteVarInt(protocolVersion, buf); err != nil {
		return err
	}

	// Host - string
	if err := proto.WriteString(hostname, buf); err != nil {
		return err
	}

	// Port - uint16
	if err := binary.Write(buf, binary.BigEndian, port); err != nil {
		return err
	}

	// Next state - varint
	if err := proto.WriteVarInt(1, buf); err != nil {
		return err
	}

	return writePacket(w, buf)
}

// https://wiki.vg/Server_List_Ping#Request
func writeJavaStatusStatusRequestPacket(w io.Writer) error {
	buf := &bytes.Buffer{}

	// Packet ID - varint
	if err := proto.WriteVarInt(0x00, buf); err != nil {
		return err
	}

	return writePacket(w, buf)
}

// https://wiki.vg/Server_List_Ping#Response
func readJavaStatusStatusResponsePacket(r io.Reader, result any) error {
	// Packet length - varint
	{
		if _, err := proto.ReadVarInt(r); err != nil {
			return err
		}
	}

	// Packet type - varint
	{
		packetType, err := proto.ReadVarInt(r)

		if err != nil {
			return err
		}

		if packetType != 0x00 {
			return fmt.Errorf("status: received unexpected packet type (expected=0x00, received=0x%02X)", packetType)
		}
	}

	// Data - string
	{
		data, err := proto.ReadString(r)

		if err != nil {
			return err
		}

		// This is valid JSON, but would leave the result without a value
		if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
			return errors.New("status: expected a JSON object, received null")
		}

		err = json.Unmarshal(data, result)

		// A field with the wrong type is skipped, and everything else is still parsed. The server is online either
		// way, so a malformed field should not be the reason for the status to fail.
		if typeError, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && len(typeError.Field) > 0 {
			return nil
		}

		if err != nil {
			return err
		}
	}

	return nil
}

// https://wiki.vg/Server_List_Ping#Ping
func writeJavaStatusPingPacket(w io.Writer, payload int64) error {
	buf := &bytes.Buffer{}

	// Packet ID - varint
	if err := proto.WriteVarInt(0x01, buf); err != nil {
		return err
	}

	// Payload - int64
	if err := binary.Write(buf, binary.BigEndian, payload); err != nil {
		return err
	}

	return writePacket(w, buf)
}

// https://wiki.vg/Server_List_Ping#Pong
func readJavaStatusPongPacket(r io.Reader, payload int64) error {
	// Packet length - varint
	{
		if _, err := proto.ReadVarInt(r); err != nil {
			return err
		}
	}

	// Packet type - varint
	{
		packetType, err := proto.ReadVarInt(r)

		if err != nil {
			return err
		}

		if packetType != 0x01 {
			return fmt.Errorf("status: received unexpected packet type (expected=0x01, received=0x%02X)", packetType)
		}
	}

	// Payload - int64
	{
		var returnPayload int64

		if err := binary.Read(r, binary.BigEndian, &returnPayload); err != nil {
			return err
		}

		if payload != returnPayload {
			return fmt.Errorf("status: received unexpected payload (expected=%X, received=%x)", payload, returnPayload)
		}
	}

	return nil
}

func formatJavaStatusResponse(ctx context.Context, serverResponse rawJavaStatus, srvRecord *response.SRVRecord, latency time.Duration) (*response.StatusModern, error) {
	motd, err := formatting.ParseContext(ctx, serverResponse.Description)

	if err != nil {
		return nil, err
	}

	samplePlayers := make([]response.SamplePlayer, 0)

	if serverResponse.Players.Sample != nil {
		for _, player := range serverResponse.Players.Sample {
			name, err := formatting.ParseContext(ctx, player.Name)

			if err != nil {
				return nil, err
			}

			samplePlayers = append(samplePlayers, response.SamplePlayer{
				ID:   parsePlayerID(player.ID),
				Name: *name,
			})
		}
	}

	version, err := formatting.ParseContext(ctx, serverResponse.Version.Name)

	if err != nil {
		return nil, err
	}

	result := &response.StatusModern{
		Version: response.Version{
			Name:     *version,
			Protocol: serverResponse.Version.Protocol,
		},
		Players: response.Players{
			Online: parsePlayerCount(serverResponse.Players.Online),
			Max:    parsePlayerCount(serverResponse.Players.Max),
			Sample: samplePlayers,
		},
		MOTD:      *motd,
		Favicon:   serverResponse.Favicon,
		SRVRecord: srvRecord,
		Latency:   latency,
		Mods:      nil,
	}

	if len(serverResponse.ModInfo.Type) > 0 {
		mods := make([]response.Mod, 0)

		for _, mod := range serverResponse.ModInfo.List {
			mods = append(mods, response.Mod{
				ID:      mod.ID,
				Version: mod.Version,
			})
		}

		result.Mods = &response.ModInfo{
			Type: serverResponse.ModInfo.Type,
			List: mods,
		}
	}

	if serverResponse.ForgeData.Mods != nil {
		mods := make([]response.Mod, 0)

		for _, mod := range serverResponse.ForgeData.Mods {
			mods = append(mods, response.Mod{
				ID:      mod.ID,
				Version: mod.Version,
			})
		}

		result.Mods = &response.ModInfo{
			Type: "FML2",
			List: mods,
		}
	}

	return result, nil
}
