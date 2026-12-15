package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/server"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const deviceUsage = "usage: cadenza-server device list | approve <code> | deny <code>"

// runDevice is the server console approving devices in Local mode (R67):
// it calls the running server on this computer with the console key from
// the data folder.
func runDevice(cfg server.Config, args []string) error {
	if !cfg.Local() {
		return fmt.Errorf("device approval is for Local mode; this server runs in %s mode", cfg.Mode)
	}
	c, err := newConsole(cfg)
	if err != nil {
		return err
	}
	cmd, code, _ := strings.Cut(strings.Join(args, " "), " ")
	if code != "" {
		cmd += " <code>"
	}
	switch cmd {
	case "list":
		var out spec.PendingDeviceList
		if err := c.call(http.MethodGet, "/v1/trusted-devices/requests", nil, &out); err != nil {
			return err
		}
		return report(map[string]any{"waiting": out.Requests})
	case "approve <code>":
		var out spec.TrustedDevice
		if err := c.call(http.MethodPost, "/v1/trusted-devices/approve", spec.DeviceCodeInput{Code: code}, &out); err != nil {
			return err
		}
		return report(map[string]any{"approved": out.Name, "device_id": out.ID})
	case "deny <code>":
		if err := c.call(http.MethodPost, "/v1/trusted-devices/deny", spec.DeviceCodeInput{Code: code}, nil); err != nil {
			return err
		}
		return report(map[string]any{"denied": code})
	}
	return errors.New(deviceUsage)
}

// console calls the local server as the server console.
type console struct {
	base string
	key  string
	http *http.Client
}

func newConsole(cfg server.Config) (*console, error) {
	b, err := os.ReadFile(filepath.Join(cfg.DataDir, server.ConsoleKeyFile))
	if err != nil {
		return nil, fmt.Errorf("read the console key (is the server running with CADENZA_DATA_DIR=%s, as this account?): %w", cfg.DataDir, err)
	}
	return &console{base: "http://" + loopbackAddr(cfg.Addr), key: strings.TrimSpace(string(b)),
		http: &http.Client{Timeout: 10 * time.Second}}, nil
}

// loopbackAddr is where this computer reaches a server listening on addr.
func loopbackAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	return net.JoinHostPort(host, port)
}

func (c *console) call(method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("reach the server at %s (is it running?): %w", c.base, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var e spec.Error
		if json.NewDecoder(resp.Body).Decode(&e) == nil && e.Error.Message != "" {
			return fmt.Errorf("%s%s", e.Error.Message, fixSuffix(e.Error.Fix))
		}
		return fmt.Errorf("the server answered %s", resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func fixSuffix(fix string) string {
	if fix == "" {
		return ""
	}
	return " (" + fix + ")"
}
