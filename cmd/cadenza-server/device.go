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

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const deviceUsage = "usage: cadenza-server device list | approve <code> | deny <code>"

const deviceHelp = deviceUsage + `

Local mode: list, approve or deny the phones and browsers asking to connect.
Run it on the server's computer while the server serves, as the same account
and with the same CADENZA_DATA_DIR and CADENZA_ADDR as the server: it reads the
console key from the data folder and calls the server on this computer.

  cadenza-server device list            show the codes waiting
  cadenza-server device approve <code>  let that phone or browser in
  cadenza-server device deny <code>     turn it away

Example, for a server started with CADENZA_ADDR=:18580:
  CADENZA_DATA_DIR=~/cadenza CADENZA_ADDR=:18580 cadenza-server device approve KQ7-4XM
`

// wantsHelp says whether the arguments ask for help rather than an action.
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "help" || a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

// runDevice is the server console approving devices in Local mode:
// it calls the running server on this computer with the console key from
// the data folder.
func runDevice(cfg app.Config, args []string, stdout io.Writer) error {
	if wantsHelp(args) {
		_, err := io.WriteString(stdout, deviceHelp)
		return err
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
		if err := c.call(http.MethodGet, "/api/v1/trusted-devices/requests", nil, &out); err != nil {
			return err
		}
		if len(out.Requests) == 0 {
			_, err := fmt.Fprintln(stdout, "No phone or browser is waiting to connect.")
			return err
		}
		return report(map[string]any{"waiting": out.Requests})
	case "approve <code>":
		var out spec.TrustedDevice
		if err := c.call(http.MethodPost, "/api/v1/trusted-devices/approve", spec.DeviceCodeInput{Code: code}, &out); err != nil {
			return err
		}
		return report(map[string]any{"approved": out.Name, "device_id": out.ID})
	case "deny <code>":
		if err := c.call(http.MethodPost, "/api/v1/trusted-devices/deny", spec.DeviceCodeInput{Code: code}, nil); err != nil {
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

func newConsole(cfg app.Config) (*console, error) {
	b, err := os.ReadFile(filepath.Join(cfg.DataDir, app.ConsoleKeyFile))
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
		return fmt.Errorf("reach the server at %s (is it running? set CADENZA_ADDR to the address it listens on): %w", c.base, err)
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
