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

const (
	encryptionTLS      = "tls"
	encryptionStartTLS = "starttls"
	encryptionNone     = "none"
)

var (
	ErrInvalidHost = errors.New("imap: host is not configured")
	ErrInvalidPort = errors.New("imap: invalid port")
)

type tool struct{ state *plugin.State }

func newTool(s *plugin.State) *tool { return &tool{state: s} }

func (t *tool) connect(ctx context.Context) (*imapclient.Client, error) {
	cfg := t.state.Config
	host := strings.TrimSpace(cfg.String("imap.host"))
	if host == "" {
		return nil, ErrInvalidHost
	}
	port := cfg.Int("imap.port")
	if port < 1 || port > 65535 {
		return nil, ErrInvalidPort
	}
	mode := strings.ToLower(cfg.String("imap.encryption"))
	if mode != encryptionTLS && mode != encryptionStartTLS && mode != encryptionNone {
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
	case encryptionTLS:
		client, err = imapclient.DialTLS(address, options)
	case encryptionStartTLS:
		client, err = imapclient.DialStartTLS(address, options)
	case encryptionNone:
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

func (t *tool) folder(name *string) string {
	if name != nil && *name != "" {
		return *name
	}
	return t.state.Config.String("imap.folder")
}
