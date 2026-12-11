package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"testing"
)

func TestStatusResponseWithoutPong(t *testing.T) {
	server, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	serverErr := make(chan error, 1)
	go func() {
		conn, err := server.Accept()
		if err != nil {
			serverErr <- err
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		for range 2 {
			number, err := varInt(reader)
			if err != nil {
				serverErr <- err
				return
			}
			if _, err := io.CopyN(io.Discard, reader, int64(number)); err != nil {
				serverErr <- err
				return
			}
		}
		var message, response bytes.Buffer
		payload := `{"version":{"protocol":775},"players":{"online":0}}`
		putVarInt(&message, 0)
		putVarInt(&message, uint32(len(payload)))
		message.WriteString(payload)
		frame(&response, message.Bytes())
		_, err = conn.Write(response.Bytes())
		serverErr <- err
	}()
	out, err := ping(context.Background(), target{Host: "127.0.0.1", Port: server.Addr().(*net.TCPAddr).Port})
	if err != nil || !out.OK || out.Online == nil || *out.Online != 0 {
		t.Fatalf("unexpected status response: %+v, %v", out, err)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
	}
}
