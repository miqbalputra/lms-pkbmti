package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v2"
)

func reportCompatibleEndpoint(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || len(raw) > 1000 || u.Scheme != "https" || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", fiber.NewError(400, "Gunakan URL HTTPS endpoint AI tanpa kredensial atau parameter")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	addr, ipErr := netip.ParseAddr(host)
	if (ipErr == nil && !reportPublicAIAddress(addr)) || (ipErr != nil && (!strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost"))) {
		return "", fiber.NewError(400, "Endpoint AI harus memakai alamat publik")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	if u.Path == "" {
		u.Path = "/v1"
	}
	if !strings.HasSuffix(u.Path, "/chat/completions") {
		u.Path += "/chat/completions"
	}
	return u.String(), nil
}

var reportCarrierGradeNAT = netip.MustParsePrefix("100.64.0.0/10")

func reportPublicAIAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !reportCarrierGradeNAT.Contains(ip)
}

func reportCompatibleTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			if !reportPublicAIAddress(ip) {
				return nil, errors.New("endpoint AI resolves to a non-public address")
			}
		}
		var dialer net.Dialer
		for _, ip := range ips {
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
		}
		return nil, errors.New("endpoint AI unreachable")
	}
	return t
}

func (s *Server) reportAIKeyCipher() (cipher.AEAD, error) {
	secret := env("REPORT_AI_ENCRYPTION_KEY", s.cfg.RefreshSecret)
	if len(secret) < 32 {
		return nil, errors.New("server AI encryption secret is unavailable")
	}
	derive := hmac.New(sha256.New, []byte(secret))
	derive.Write([]byte("lms report AI key encryption"))
	block, err := aes.NewCipher(derive.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (s *Server) reportSealAIKey(endpoint, key string) (string, error) {
	aead, err := s.reportAIKeyCipher()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, []byte(key), []byte(endpoint))), nil
}

func (s *Server) reportOpenAIKey(endpoint, sealed string) (string, error) {
	aead, err := s.reportAIKeyCipher()
	if err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(data) < aead.NonceSize()+aead.Overhead() {
		return "", errors.New("invalid encrypted AI key")
	}
	clear, err := aead.Open(nil, data[:aead.NonceSize()], data[aead.NonceSize():], []byte(endpoint))
	return string(clear), err
}
