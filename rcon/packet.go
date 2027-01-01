package rcon

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
)

const (
	packetTypeResponse      = 0
	packetTypeCommand       = 2
	packetTypeLoginResponse = 2
	packetTypeLogin         = 3

	// packetTypeMarker is not a type that the server knows of, which makes it respond with an error.
	packetTypeMarker = 200

	// maxPayloadLength is the amount of characters that the server splits a longer response at.
	maxPayloadLength = 4096
	// minPacketLength is the size of the request ID and type fields that every packet length includes.
	minPacketLength = 8
	// maxPacketLength is the largest packet length accepted from the server.
	maxPacketLength = math.MaxUint16
)

// packet is a single packet, in either direction.
type packet struct {
	RequestID int32
	Type      int32
	Payload   string
}

// readPacket reads a packet from the binary reader.
func readPacket(r io.Reader) (*packet, error) {
	var length int32

	// Length - int32
	{
		if err := binary.Read(r, binary.LittleEndian, &length); err != nil {
			return nil, err
		}

		if length < minPacketLength || length > maxPacketLength {
			return nil, ErrInvalidPacketLength
		}
	}

	data := make([]byte, length)

	// A large packet can arrive in multiple pieces
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}

	return &packet{
		RequestID: int32(binary.LittleEndian.Uint32(data)),
		Type:      int32(binary.LittleEndian.Uint32(data[4:])),
		// The payload is null-terminated, which is followed by another null byte as padding
		Payload: string(bytes.TrimRight(data[8:], "\x00")),
	}, nil
}

// writePacket writes a packet to the binary writer.
func writePacket(w io.Writer, value packet) error {
	buf := &bytes.Buffer{}

	// Length - int32
	if err := binary.Write(buf, binary.LittleEndian, int32(minPacketLength+len(value.Payload)+2)); err != nil {
		return err
	}

	// Request ID - int32
	if err := binary.Write(buf, binary.LittleEndian, value.RequestID); err != nil {
		return err
	}

	// Type - int32
	if err := binary.Write(buf, binary.LittleEndian, value.Type); err != nil {
		return err
	}

	// Payload - null-terminated string, then a byte of padding
	if _, err := buf.WriteString(value.Payload + "\x00\x00"); err != nil {
		return err
	}

	_, err := io.Copy(w, buf)

	return err
}
