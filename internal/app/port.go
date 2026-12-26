package app

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
)

// ListenFile is the file in the data folder that keeps the port the server
// picked on its first start, so phones, browsers and paired CLIs find it at the same address
// after a restart.
const ListenFile = "server.json"

// The range a port is picked from: above the well-known and registered ports
// people usually run, below the systems' temporary-port ranges (Linux 32768+,
// macOS and Windows 49152+).
const portMin, portMax = 20000, 32767

type listenRecord struct {
	Port int `json:"port"`
}

// AutoListen reports whether the listen address comes from the data folder
// rather than CADENZA_ADDR.
func (c Config) AutoListen() bool { return c.autoAddr }

// ResolveListen gives a server without CADENZA_ADDR its port: the one saved in
// the data folder, or on the first start a free one. If the saved port is
// taken, it picks a new one and says so in note. SaveListen keeps the port.
func (c *Config) ResolveListen() (note string, err error) {
	if !c.autoAddr {
		return "", nil
	}
	saved, _ := readListen(c.DataDir)
	port := saved
	if port == 0 || !portFree(port) {
		if port, err = pickPort(); err != nil {
			return "", err
		}
		if saved != 0 {
			note = fmt.Sprintf("port %d, saved from an earlier start, is in use, so the server now listens on %d. "+
				"Phones and CLIs connected at the old address need the new one; set CADENZA_ADDR to keep a fixed port.", saved, port)
		}
	}
	c.setPort(port)
	return note, nil
}

// SaveListen keeps the port of a server without CADENZA_ADDR for its next
// start and its commands. Call it once the server holds its database: a
// second server for the same data stops there, and must not move the first.
func (c *Config) SaveListen() error {
	if !c.autoAddr {
		return nil
	}
	_, p, err := net.SplitHostPort(c.Addr)
	if err != nil {
		return err
	}
	port, err := strconv.Atoi(p)
	if err != nil {
		return err
	}
	if saved, err := readListen(c.DataDir); err == nil && saved == port {
		return nil
	}
	return writeListen(c.DataDir, port)
}

// FirstListen picks and saves the port of a server that never started, so
// `cadenza-server address` can show the addresses it will have. It keeps a
// saved port even when taken: that is the running server.
func (c *Config) FirstListen() error {
	if !c.autoAddr {
		return nil
	}
	if port, err := readListen(c.DataDir); err == nil && port != 0 {
		return nil
	}
	port, err := pickPort()
	if err != nil {
		return err
	}
	return writeListen(c.DataDir, port)
}

// SavedListen sets the address the running server uses, read from the data
// folder, for the server's own commands (device, open). It never picks one.
func (c *Config) SavedListen() {
	if !c.autoAddr {
		return
	}
	if port, err := readListen(c.DataDir); err == nil && port != 0 {
		c.setPort(port)
	}
}

func (c *Config) setPort(port int) {
	c.Addr = ":" + strconv.Itoa(port)
	if c.autoURL {
		old := c.PublicURL
		c.PublicURL = "http://localhost:" + strconv.Itoa(port)
		if c.Hosted.WebURL == old {
			c.Hosted.WebURL = c.PublicURL
		}
	}
}

func readListen(dir string) (int, error) {
	b, err := os.ReadFile(filepath.Join(dir, ListenFile))
	if err != nil {
		return 0, err
	}
	var r listenRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return 0, err
	}
	if r.Port <= 0 || r.Port > 65535 {
		return 0, errors.New("bad port")
	}
	return r.Port, nil
}

func writeListen(dir string, port int) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create the data folder %s: %w", dir, err)
	}
	b, _ := json.Marshal(listenRecord{Port: port})
	return os.WriteFile(filepath.Join(dir, ListenFile), append(b, '\n'), 0o600)
}

func portFree(port int) bool {
	l, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}

func pickPort() (int, error) {
	for range 50 {
		n, err := rand.Int(rand.Reader, big.NewInt(portMax-portMin+1))
		if err != nil {
			return 0, err
		}
		if p := portMin + int(n.Int64()); portFree(p) {
			return p, nil
		}
	}
	return 0, errors.New("no free port between 20000 and 32767; set CADENZA_ADDR to choose one")
}
