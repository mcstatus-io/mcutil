package status

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/mcstatus-io/mcutil/v4/proto"
	"github.com/mcstatus-io/mcutil/v4/response"
)

// rawForgeData is the information about the mods of a server that is running Forge for Minecraft 1.13 or above.
type rawForgeData struct {
	FMLNetworkVersion int `json:"fmlNetworkVersion"`
	Mods              []struct {
		ID      string `json:"modId"`
		Version string `json:"modmarker"`
	} `json:"mods"`
	// Data contains the mods in a binary format since Minecraft 1.18, which leaves the list of mods empty.
	Data *string `json:"d"`
}

// formatForgeMods returns the mods of the server, or nil if it is not running Forge.
func formatForgeMods(data rawForgeData) *response.ModInfo {
	if data.Mods == nil && data.Data == nil {
		return nil
	}

	result := &response.ModInfo{
		Type: fmt.Sprintf("FML%d", data.FMLNetworkVersion),
		List: make([]response.Mod, 0),
	}

	// The network version was reset in Minecraft 1.20.2, along with what it is called
	if data.FMLNetworkVersion == 0 {
		result.Type = "FORGE"
	}

	for _, mod := range data.Mods {
		result.List = append(result.List, response.Mod{
			ID:      mod.ID,
			Version: mod.Version,
		})
	}

	if data.Data != nil {
		result.List = append(result.List, parseForgeData(decodeForgeData(*data.Data), data.FMLNetworkVersion)...)
	}

	return result
}

// decodeForgeData returns the binary data that is stored in the text. Each character contains 15 bits of it, and the
// first two of them are the length of the data.
// https://github.com/MinecraftForge/MinecraftForge/blob/1.20.x/src/main/java/net/minecraftforge/network/ServerStatusPing.java
func decodeForgeData(text string) []byte {
	characters := []rune(text)

	if len(characters) < 2 {
		return nil
	}

	var (
		length = int(characters[0]&0x7FFF) | int(characters[1]&0x7FFF)<<15
		result = make([]byte, 0, len(characters)*2)
		buffer uint32
		bits   int
	)

	for _, character := range characters[2:] {
		buffer |= uint32(character&0x7FFF) << bits
		bits += 15

		for bits >= 8 {
			result = append(result, byte(buffer))
			buffer >>= 8
			bits -= 8
		}
	}

	return result[:min(length, len(result))]
}

// parseForgeData returns the mods in the binary data. Anything after malformed or missing data is left out.
func parseForgeData(data []byte, networkVersion int) []response.Mod {
	var (
		result = make([]response.Mod, 0)
		r      = bytes.NewReader(data)
		count  uint16
	)

	// Is truncated - bool
	if _, err := r.ReadByte(); err != nil {
		return result
	}

	// Amount of mods - uint16
	if err := binary.Read(r, binary.BigEndian, &count); err != nil {
		return result
	}

	for range count {
		mod, err := readForgeMod(r, networkVersion)

		if err != nil {
			break
		}

		result = append(result, *mod)
	}

	return result
}

// readForgeMod reads a mod from the binary reader, and skips the channels that belong to it.
func readForgeMod(r io.Reader, networkVersion int) (*response.Mod, error) {
	// Amount of channels, and whether the version is left out - varint
	flags, err := proto.ReadVarInt(r)

	if err != nil {
		return nil, err
	}

	// ID - string
	id, err := proto.ReadString(r)

	if err != nil {
		return nil, err
	}

	// Version - string
	// This is left out if the mod does not have to be installed on the client.
	var version []byte

	if flags&1 == 0 {
		if version, err = proto.ReadString(r); err != nil {
			return nil, err
		}
	}

	for range uint32(flags) >> 1 {
		// Channel name - string
		if _, err := proto.ReadString(r); err != nil {
			return nil, err
		}

		// Channel version - varint, or a string before Minecraft 1.20.2
		if networkVersion == 0 {
			_, err = proto.ReadVarInt(r)
		} else {
			_, err = proto.ReadString(r)
		}

		if err != nil {
			return nil, err
		}

		// Is channel required - bool
		if _, err := io.CopyN(io.Discard, r, 1); err != nil {
			return nil, err
		}
	}

	return &response.Mod{
		ID:      string(id),
		Version: string(version),
	}, nil
}
