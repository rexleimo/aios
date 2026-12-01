package proxy

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var errSOCKS = errors.New("CDP proxy connection failed")
var noDeadline time.Time

func socksDialer(proxy *url.URL) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, portText, err := net.SplitHostPort(address)
		if err != nil {
			return nil, errSOCKS
		}
		port, err := strconv.ParseUint(portText, 10, 16)
		if err != nil {
			return nil, errSOCKS
		}
		proxyAddress := proxy.Host
		if proxy.Port() == "" {
			proxyAddress = net.JoinHostPort(proxy.Hostname(), "1080")
		}
		conn, err := (&net.Dialer{}).DialContext(ctx, network, proxyAddress)
		if err != nil {
			return nil, errSOCKS
		}
		cancel := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer cancel()
		if deadline, ok := ctx.Deadline(); ok {
			_ = conn.SetDeadline(deadline)
		}
		ip := net.ParseIP(host)
		if ip == nil && (proxy.Scheme == "socks5" || proxy.Scheme == "socks4") {
			addresses, lookupErr := net.DefaultResolver.LookupIPAddr(ctx, host)
			if lookupErr != nil {
				conn.Close()
				return nil, errSOCKS
			}
			for _, candidate := range addresses {
				if proxy.Scheme == "socks5" || candidate.IP.To4() != nil {
					ip = candidate.IP
					break
				}
			}
			if ip == nil {
				conn.Close()
				return nil, errSOCKS
			}
		}
		if strings.HasPrefix(proxy.Scheme, "socks4") {
			err = connect4(conn, proxy, host, ip, uint16(port))
		} else if proxy.Scheme == "socks5" || proxy.Scheme == "socks5h" {
			err = connect5(conn, proxy, host, ip, uint16(port))
		} else {
			err = errSOCKS
		}
		if err != nil || ctx.Err() != nil {
			conn.Close()
			return nil, errSOCKS
		}
		_ = conn.SetDeadline(noDeadline)
		return conn, nil
	}
}

func connect4(conn net.Conn, proxy *url.URL, host string, ip net.IP, port uint16) error {
	user := ""
	if proxy.User != nil {
		user = proxy.User.Username()
	}
	if strings.ContainsRune(user, 0) || strings.ContainsRune(host, 0) {
		return errSOCKS
	}
	address := []byte{0, 0, 0, 1}
	domain := ""
	if ip != nil {
		address = ip.To4()
		if address == nil {
			return errSOCKS
		}
	} else if proxy.Scheme == "socks4a" {
		domain = host + "\x00"
	} else {
		return errSOCKS
	}
	request := []byte{4, 1, byte(port >> 8), byte(port)}
	request = append(request, address...)
	request = append(request, []byte(user+"\x00"+domain)...)
	if _, err := conn.Write(request); err != nil {
		return errSOCKS
	}
	var response [8]byte
	if _, err := io.ReadFull(conn, response[:]); err != nil || response[1] != 90 {
		return errSOCKS
	}
	return nil
}

func connect5(conn net.Conn, proxy *url.URL, host string, ip net.IP, port uint16) error {
	methods := []byte{5, 1, 0}
	if proxy.User != nil {
		methods = []byte{5, 2, 0, 2}
	}
	if _, err := conn.Write(methods); err != nil {
		return errSOCKS
	}
	var answer [2]byte
	if _, err := io.ReadFull(conn, answer[:]); err != nil || answer[0] != 5 {
		return errSOCKS
	}
	if answer[1] == 2 {
		if proxy.User == nil {
			return errSOCKS
		}
		user := proxy.User.Username()
		password, _ := proxy.User.Password()
		if len(user) > 255 || len(password) > 255 {
			return errSOCKS
		}
		message := append([]byte{1, byte(len(user))}, []byte(user)...)
		message = append(message, byte(len(password)))
		message = append(message, []byte(password)...)
		if _, err := conn.Write(message); err != nil {
			return errSOCKS
		}
		if _, err := io.ReadFull(conn, answer[:]); err != nil || answer[0] != 1 || answer[1] != 0 {
			return errSOCKS
		}
	} else if answer[1] != 0 {
		return errSOCKS
	}
	request := []byte{5, 1, 0}
	if ip4 := ip.To4(); ip4 != nil {
		request = append(request, 1)
		request = append(request, ip4...)
	} else if ip != nil {
		request = append(request, 4)
		request = append(request, ip.To16()...)
	} else {
		if len(host) > 255 {
			return errSOCKS
		}
		request = append(request, 3, byte(len(host)))
		request = append(request, []byte(host)...)
	}
	request = binary.BigEndian.AppendUint16(request, port)
	if _, err := conn.Write(request); err != nil {
		return errSOCKS
	}
	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil || header[0] != 5 || header[1] != 0 {
		return errSOCKS
	}
	size := 0
	switch header[3] {
	case 1:
		size = 4
	case 4:
		size = 16
	case 3:
		var length [1]byte
		if _, err := io.ReadFull(conn, length[:]); err != nil {
			return errSOCKS
		}
		size = int(length[0])
	default:
		return errSOCKS
	}
	_, err := io.CopyN(io.Discard, conn, int64(size+2))
	if err != nil {
		return errSOCKS
	}
	return nil
}
