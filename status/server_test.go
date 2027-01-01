package status_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"unicode/utf16"

	"github.com/mcstatus-io/mcutil/v4/proto"
)

// serveTCP starts a server that sends the response to every connection, and returns its port.
func serveTCP(t *testing.T, response []byte) uint16 {
	ln, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()

			if err != nil {
				return
			}

			go func() {
				defer conn.Close()

				conn.Write(response)

				// Hold the connection open until the client hangs up
				io.Copy(io.Discard, conn)
			}()
		}
	}()

	return uint16(ln.Addr().(*net.TCPAddr).Port)
}

// serveJava starts a Java Edition server with the JSON string as its status, and returns its port. It closes the
// connection instead of answering a ping if answerPing is not set.
func serveJava(t *testing.T, status string, answerPing bool) uint16 {
	ln, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { ln.Close() })

	// readPacket reads a packet and returns its ID and data.
	readPacket := func(conn net.Conn) ([]byte, error) {
		length, err := proto.ReadVarInt(conn)

		if err != nil {
			return nil, err
		}

		data := make([]byte, length)

		_, err = io.ReadFull(conn, data)

		return data, err
	}

	handle := func(conn net.Conn) {
		defer conn.Close()

		// Handshake and status request
		for range 2 {
			if _, err := readPacket(conn); err != nil {
				return
			}
		}

		conn.Write(statusPacket(status))

		ping, err := readPacket(conn)

		if err != nil || !answerPing {
			return
		}

		// The pong packet is the same as the ping packet
		proto.WriteVarInt(int32(len(ping)), conn)
		conn.Write(ping)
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

// statusPacket returns a status response packet with the JSON string as its data.
func statusPacket(status string) []byte {
	data := &bytes.Buffer{}
	proto.WriteVarInt(0x00, data)
	proto.WriteString(status, data)

	packet := &bytes.Buffer{}
	proto.WriteVarInt(int32(data.Len()), packet)
	packet.Write(data.Bytes())

	return packet.Bytes()
}

// legacyPacket returns the kick packet that a server responds with to a legacy ping.
func legacyPacket(status string) []byte {
	data := utf16.Encode([]rune(status))

	packet := &bytes.Buffer{}
	packet.WriteByte(0xFF)
	binary.Write(packet, binary.BigEndian, uint16(len(data)))
	binary.Write(packet, binary.BigEndian, data)

	return packet.Bytes()
}

// unconnectedPong returns an unconnected pong packet with the server ID, which declares the length for it.
func unconnectedPong(serverID string, length int) []byte {
	packet := &bytes.Buffer{}

	// Type, time, server GUID and magic
	packet.WriteByte(0x1C)
	packet.Write(make([]byte, 32))

	binary.Write(packet, binary.BigEndian, uint16(length))
	packet.WriteString(serverID)

	return packet.Bytes()
}

// serveUDP starts a server that responds to every packet with the response, and returns its port.
func serveUDP(t *testing.T, response []byte) uint16 {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { conn.Close() })

	go func() {
		for {
			_, address, err := conn.ReadFrom(make([]byte, 64))

			if err != nil {
				return
			}

			conn.WriteTo(response, address)
		}
	}()

	return uint16(conn.LocalAddr().(*net.UDPAddr).Port)
}

// serveBedrock starts a Bedrock Edition server with the server ID, and returns its port.
func serveBedrock(t *testing.T, serverID string) uint16 {
	return serveUDP(t, unconnectedPong(serverID, len(serverID)))
}
