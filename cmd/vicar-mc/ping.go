package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/CoreMatch/Vicar/monitor"
)

// The status handshake uses the same Minecraft protocol version as the previous probe.
const protocolVersion = 775
const maxStatusPacket = 512 * 1024

func putVarInt(buf *bytes.Buffer, value uint32) {
	for value > 0x7f {
		buf.WriteByte(byte(value&0x7f) | 0x80)
		value >>= 7
	}
	buf.WriteByte(byte(value))
}

func varInt(reader io.ByteReader) (uint32, error) {
	var value uint32
	for shift := range 5 {
		b, err := reader.ReadByte()
		if err != nil {
			return 0, err
		}
		if shift == 4 && b > 0x0f {
			return 0, errors.New("invalid Minecraft VarInt")
		}
		value |= uint32(b&0x7f) << (7 * shift)
		if b&0x80 == 0 {
			return value, nil
		}
	}
	return 0, errors.New("invalid Minecraft VarInt")
}

func frame(output *bytes.Buffer, packet []byte) {
	putVarInt(output, uint32(len(packet)))
	output.Write(packet)
}

func ping(ctx context.Context, t target) (monitor.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 2200*time.Millisecond)
	defer cancel()
	t = resolve(ctx, t)
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(t.Host, strconv.Itoa(t.Port)))
	if err != nil {
		return monitor.Result{}, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return monitor.Result{}, err
	}

	var handshake, request bytes.Buffer
	putVarInt(&handshake, 0)
	putVarInt(&handshake, protocolVersion)
	putVarInt(&handshake, uint32(len(t.Host)))
	handshake.WriteString(t.Host)
	handshake.Write(binary.BigEndian.AppendUint16(nil, uint16(t.Port)))
	putVarInt(&handshake, 1)
	frame(&request, handshake.Bytes())
	frame(&request, []byte{0})
	if _, err := conn.Write(request.Bytes()); err != nil {
		return monitor.Result{}, err
	}
	return readStatus(bufio.NewReader(conn))
}

// Minecraft DNS SRV applies to names using the default port.
func resolve(ctx context.Context, t target) target {
	if t.Port != 25565 || net.ParseIP(t.Host) != nil || strings.EqualFold(t.Host, "localhost") {
		return t
	}
	_, records, err := net.DefaultResolver.LookupSRV(ctx, "minecraft", "tcp", t.Host)
	if err == nil && len(records) > 0 {
		return target{Host: strings.TrimSuffix(records[0].Target, "."), Port: int(records[0].Port)}
	}
	return t
}

func readStatus(reader *bufio.Reader) (monitor.Result, error) {
	size, err := varInt(reader)
	if err != nil || size == 0 || size > maxStatusPacket {
		return monitor.Result{}, errors.New("invalid Minecraft status packet length")
	}
	buff := make([]byte, size)
	if _, err := io.ReadFull(reader, buff); err != nil {
		return monitor.Result{}, err
	}
	packet := bytes.NewReader(buff)
	packetID, err := varInt(packet)
	if err != nil || packetID != 0 {
		return monitor.Result{}, errors.New("unexpected Minecraft status packet")
	}
	textSize, err := varInt(packet)
	if err != nil || int(textSize) != packet.Len() {
		return monitor.Result{}, errors.New("invalid Minecraft status string length")
	}
	var status struct {
		Players struct {
			Online json.RawMessage `json:"online"`
		} `json:"players"`
	}
	if err := json.Unmarshal(buff[len(buff)-packet.Len():], &status); err != nil {
		return monitor.Result{}, err
	}
	result := monitor.Result{OK: true}
	var count *float64
	if json.Unmarshal(status.Players.Online, &count) == nil && count != nil &&
		*count >= 0 && *count <= (1<<53)-1 && *count == float64(int64(*count)) {
		online := int(*count)
		if float64(online) == *count {
			result.Online = &online
		}
	}
	return result, nil
}
