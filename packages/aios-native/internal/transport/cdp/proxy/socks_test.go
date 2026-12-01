package proxy

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSOCKSRemoteDNSAndLocalIPOverRealHTTP(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "fixture-ok") }))
	defer target.Close()
	for _, scheme := range []string{"socks4", "socks4a", "socks5", "socks5h"} {
		t.Run(scheme, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal("proxy fixture failed")
			}
			defer listener.Close()
			done := make(chan bool, 1)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					done <- false
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
				reader := bufio.NewReader(conn)
				host := ""
				if strings.HasPrefix(scheme, "socks4") {
					header := make([]byte, 8)
					if _, err = io.ReadFull(reader, header); err != nil {
						done <- false
						return
					}
					_, err = reader.ReadString(0)
					if scheme == "socks4a" {
						host, err = reader.ReadString(0)
						host = strings.TrimSuffix(host, "\x00")
					} else {
						host = net.IP(header[4:8]).String()
					}
					if err != nil {
						done <- false
						return
					}
					_, err = conn.Write([]byte{0, 90, 0, 0, 0, 0, 0, 0})
				} else {
					header := make([]byte, 2)
					if _, err = io.ReadFull(reader, header); err != nil {
						done <- false
						return
					}
					methods := make([]byte, int(header[1]))
					_, _ = io.ReadFull(reader, methods)
					_, _ = conn.Write([]byte{5, 2})
					_, _ = io.ReadFull(reader, header)
					user := make([]byte, int(header[1]))
					_, _ = io.ReadFull(reader, user)
					length, _ := reader.ReadByte()
					password := make([]byte, int(length))
					_, _ = io.ReadFull(reader, password)
					if string(user) != "fixture-user" || string(password) != "fixture-password" {
						done <- false
						return
					}
					_, _ = conn.Write([]byte{1, 0})
					request := make([]byte, 4)
					if _, err = io.ReadFull(reader, request); err != nil {
						done <- false
						return
					}
					if request[3] == 3 {
						length, _ := reader.ReadByte()
						domain := make([]byte, int(length))
						_, _ = io.ReadFull(reader, domain)
						host = string(domain)
					} else {
						address := make([]byte, 4)
						_, _ = io.ReadFull(reader, address)
						host = net.IP(address).String()
					}
					_, _ = io.CopyN(io.Discard, reader, 2)
					_, err = conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				}
				remote := strings.HasSuffix(scheme, "a") || strings.HasSuffix(scheme, "h")
				if err != nil || remote && host != "owned.invalid" || !remote && host != "127.0.0.1" {
					done <- false
					return
				}
				destination, err := net.Dial("tcp", strings.TrimPrefix(target.URL, "http://"))
				if err != nil {
					done <- false
					return
				}
				defer destination.Close()
				go io.Copy(destination, reader)
				_, _ = io.Copy(conn, destination)
				done <- true
			}()
			proxyURL, _ := url.Parse(scheme + "://fixture-user:fixture-password@" + listener.Addr().String())
			tr := &transport{selectProxy: func(*http.Request) (*url.URL, error) { return proxyURL, nil }}
			defer tr.close()
			host := "127.0.0.1"
			if scheme == "socks4a" || scheme == "socks5h" {
				host = "owned.invalid"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			request, _ := http.NewRequestWithContext(ctx, "GET", "http://"+host+"/", nil)
			request.Close = true
			response, err := (&http.Client{Transport: tr}).Do(request)
			if err != nil {
				t.Fatal("SOCKS fixture HTTP connection failed")
			}
			data, _ := io.ReadAll(response.Body)
			response.Body.Close()
			tr.close()
			if string(data) != "fixture-ok" {
				t.Fatal("SOCKS HTTP response differs")
			}
			select {
			case ok := <-done:
				if !ok {
					t.Fatal("SOCKS address/auth handshake differs")
				}
			case <-ctx.Done():
				t.Fatal("SOCKS fixture cleanup did not complete")
			}
		})
	}
}
