package imap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/wmentor/go-magnetar/internal/plugin"
)

type Tool struct{ state *plugin.State }

func New(s *plugin.State) *Tool { return &Tool{state: s} }

func (t *Tool) connect(ctx context.Context) (*imapclient.Client, error) {
	cfg := t.state.Config
	host := strings.TrimSpace(cfg.String("imap.host"))
	if host == "" {
		return nil, errors.New("imap: host is not configured")
	}
	port := cfg.Int("imap.port")
	if port == 0 {
		port = 993
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("imap: invalid port")
	}
	mode := strings.ToLower(cfg.String("imap.encryption"))
	if mode == "" {
		mode = "tls"
	}
	if mode != "tls" && mode != "starttls" && mode != "none" {
		return nil, errors.New("imap: encryption must be tls, starttls, or none")
	}
	if cfg.String("imap.username") == "" || cfg.String("imap.password") == "" {
		return nil, errors.New("imap: username and password are required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	address := net.JoinHostPort(host, fmt.Sprint(port))
	options := &imapclient.Options{Dialer: &net.Dialer{Timeout: 30 * time.Second}}
	var client *imapclient.Client
	var err error
	switch mode {
	case "tls":
		client, err = imapclient.DialTLS(address, options)
	case "starttls":
		client, err = imapclient.DialStartTLS(address, options)
	case "none":
		client, err = imapclient.DialInsecure(address, options)
	}
	if err != nil {
		return nil, fmt.Errorf("imap: connect: %w", err)
	}
	if err := client.Login(cfg.String("imap.username"), cfg.String("imap.password")).Wait(); err != nil {
		client.Close()
		return nil, fmt.Errorf("imap: login: %w", err)
	}
	return client, nil
}

func (t *Tool) folder(name string) string {
	if name != "" {
		return name
	}
	if configured := t.state.Config.String("imap.folder"); configured != "" {
		return configured
	}
	return "INBOX"
}
