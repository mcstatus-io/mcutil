package rcon_test

import (
	"bytes"
	"encoding/binary"
	"net"
	"testing"

	"github.com/mcstatus-io/mcutil/v4/rcon"
)

const password = "abc123"

// serve starts an RCON server that calls the function for every command, and returns its port. It is as strict as the
// official server, which closes the connection unless it receives exactly one packet at a time.
func serve(t *testing.T, respond func(conn net.Conn, requestID int32, command string)) uint16 {
	ln, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { ln.Close() })

	handle := func(conn net.Conn) {
		defer conn.Close()

		data := make([]byte, 1460)

		for {
			n, err := conn.Read(data)

			if err != nil || n < 14 || int(binary.LittleEndian.Uint32(data)) != n-4 {
				return
			}

			var (
				requestID  = int32(binary.LittleEndian.Uint32(data[4:]))
				packetType = binary.LittleEndian.Uint32(data[8:])
				payload    = string(data[12 : n-2])
			)

			switch packetType {
			case 3:
				{
					if payload != password {
						requestID = -1
					}

					conn.Write(encodePacket(requestID, 2, ""))

					break
				}
			case 2:
				{
					respond(conn, requestID, payload)

					break
				}
			default:
				{
					conn.Write(encodePacket(requestID, 0, "Unknown request c8"))

					break
				}
			}
		}
	}

	go func() {
		for {
			conn, err := ln.Accept()

			if err != nil {
				return
			}

			go handle(conn)
		}
	}()

	return uint16(ln.Addr().(*net.TCPAddr).Port)
}

// encodePacket returns a packet of the server.
func encodePacket(requestID, packetType int32, payload string) []byte {
	packet := &bytes.Buffer{}

	binary.Write(packet, binary.LittleEndian, int32(len(payload)+10))
	binary.Write(packet, binary.LittleEndian, requestID)
	binary.Write(packet, binary.LittleEndian, packetType)
	packet.WriteString(payload + "\x00\x00")

	return packet.Bytes()
}

// login returns a client that is logged in to the server.
func login(t *testing.T, port uint16) *rcon.Client {
	client, err := rcon.Dial("127.0.0.1", port)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { client.Close() })

	if err := client.Login(password); err != nil {
		t.Fatal(err)
	}

	return client
}
