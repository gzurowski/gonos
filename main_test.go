package main

import (
	"context"
	"net"
	"net/http"
	"testing"
)

func TestServeStopsOnCancel(t *testing.T) {
	// Arrange
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	errc := make(chan error, 1)
	go func() { errc <- serve(ctx, ln, http.NotFoundHandler()) }()

	resp, err := http.Get("http://" + ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	// Act
	cancel()

	// Assert
	if err := <-errc; err != nil {
		t.Errorf("serve after cancel: %v, want nil", err)
	}
}
