package rcon

import (
	"strings"
	"unicode/utf16"
)

// command is a command that was sent to the server.
type command struct {
	// isRun is set if the command was sent using Run(), so nothing is waiting for the response to it.
	isRun     bool
	requestID int32
	// markerID is the request ID of the packet that finds the end of a response which is split over multiple packets.
	markerID int32
	response strings.Builder
	done     chan struct{}
}

// commandList are the commands that are missing a part of their response.
type commandList struct {
	// pending are the commands by every request ID that belongs to them.
	pending map[int32]*command
	// latest is the command that was sent last, unless it has been responded to.
	latest *command
}

// isPossiblySplit returns whether there might be more packets to a response after the one with the payload. The
// server splits a response by its length in UTF-16, regardless of the encoding that it is sent in.
func isPossiblySplit(payload string) bool {
	return len(utf16.Encode([]rune(payload))) == maxPayloadLength
}
