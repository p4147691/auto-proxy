package main

import (
	"bufio"
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed origin.txt
var bundle embed.FS

const bind = "127.0.0.1:25487"
const limit = 16384

var invalid = errors.New("invalid_profile")

func profile(src []byte) ([]byte, error) {
	if len(src) == 0 || len(src) > limit {
		return nil, invalid
	}
	// Never give WireProxy any sections or directives supplied verbatim.
	groups := map[string]map[string]string{"Interface": {}, "Peer": {}}
	allowed := map[string]map[string]bool{"Interface": {"PrivateKey": true, "Address": true, "DNS": true, "MTU": true}, "Peer": {"PublicKey": true, "PresharedKey": true, "Endpoint": true, "AllowedIPs": true, "PersistentKeepalive": true}}
	current := ""
	sections := map[string]bool{}
	scanner := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(src, []byte{239, 187, 191})))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if i := strings.IndexAny(line, "#;"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			current = line[1 : len(line)-1]
			if groups[current] == nil || sections[current] {
				return nil, invalid
			}
			sections[current] = true
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !ok || !allowed[current][key] || value == "" || strings.ContainsAny(value, "\r\n\x00") || groups[current][key] != "" {
			return nil, invalid
		}
		groups[current][key] = value
	}
	if scanner.Err() != nil {
		return nil, invalid
	}
	i, p := groups["Interface"], groups["Peer"]
	for _, v := range []string{i["PrivateKey"], p["PublicKey"]} {
		k, e := base64.StdEncoding.Strict().DecodeString(v)
		if e != nil || len(k) != 32 {
			return nil, invalid
		}
	}
	if v := p["PresharedKey"]; v != "" {
		k, e := base64.StdEncoding.Strict().DecodeString(v)
		if e != nil || len(k) != 32 {
			return nil, invalid
		}
	}
	for _, v := range []string{i["Address"], p["AllowedIPs"]} {
		if v == "" {
			return nil, invalid
		}
		for _, a := range strings.Split(v, ",") {
			if _, e := netip.ParsePrefix(strings.TrimSpace(a)); e != nil {
				return nil, invalid
			}
		}
	}
	if v := i["DNS"]; v != "" {
		for _, a := range strings.Split(v, ",") {
			if _, e := netip.ParseAddr(strings.TrimSpace(a)); e != nil {
				return nil, invalid
			}
		}
	}
	host, port, e := net.SplitHostPort(p["Endpoint"])
	portNum, e2 := strconv.Atoi(port)
	// Proton profiles use an IP endpoint; do not initiate external DNS for an arbitrary input.
	if e != nil || e2 != nil || portNum < 1 || portNum > 65535 {
		return nil, invalid
	}
	addr, e := netip.ParseAddr(host)
	if e != nil || !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.Zone() != "" {
		return nil, invalid
	}
	for _, n := range []struct {
		v        string
		min, max int
	}{{i["MTU"], 576, 9000}, {p["PersistentKeepalive"], 0, 65535}} {
		if n.v != "" {
			v, e := strconv.Atoi(n.v)
			if e != nil || v < n.min || v > n.max {
				return nil, invalid
			}
		}
	}
	var out strings.Builder
	for _, g := range []struct {
		name   string
		fields []string
	}{{"Interface", []string{"PrivateKey", "Address", "DNS", "MTU"}}, {"Peer", []string{"PublicKey", "PresharedKey", "Endpoint", "AllowedIPs", "PersistentKeepalive"}}} {
		fmt.Fprintf(&out, "[%s]\n", g.name)
		for _, k := range g.fields {
			if v := groups[g.name][k]; v != "" {
				fmt.Fprintf(&out, "%s = %s\n", k, v)
			}
		}
		out.WriteByte('\n')
	}
	return []byte(out.String()), nil
}

type response struct {
	State string `json:"state"`
}
type request struct {
	Command string `json:"command"`
}

func readMessage(r io.Reader) (request, error) {
	var n uint32
	if e := binary.Read(r, binary.LittleEndian, &n); e != nil {
		return request{}, e
	}
	if n == 0 || n > 4096 {
		return request{}, errors.New("invalid_size")
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(r, b); e != nil {
		return request{}, e
	}
	var v request
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&v); e != nil {
		return request{}, e
	}
	if d.Decode(&struct{}{}) != io.EOF {
		return request{}, errors.New("invalid_json")
	}
	return v, nil
}

func writeMessage(w io.Writer, s string) error {
	b, e := json.Marshal(response{s})
	if e != nil {
		return e
	}
	if e = binary.Write(w, binary.LittleEndian, uint32(len(b))); e != nil {
		return e
	}
	_, e = w.Write(b)
	return e
}

type helper struct {
	dir     string
	child   *exec.Cmd
	done    chan error
	release func()
}

func (h *helper) running() bool {
	if h.child == nil {
		return false
	}
	select {
	case <-h.done:
		h.child = nil
		if h.release != nil {
			h.release()
			h.release = nil
		}
		return false
	default:
		return true
	}
}
func (h *helper) stop() {
	if h.running() {
		_ = h.child.Process.Kill()
		<-h.done
		h.child = nil
	}
	if h.release != nil {
		h.release()
		h.release = nil
	}
}
func (h *helper) status() string {
	if h.running() {
		return "listening"
	}
	if _, e := os.Stat(filepath.Join(h.dir, "profile.conf")); e != nil {
		return "needs_profile"
	}
	return "stopped"
}
func (h *helper) start() string {
	if h.running() {
		return "listening"
	}
	if h.status() == "needs_profile" {
		return "needs_profile"
	}
	ln, e := net.Listen("tcp", bind)
	if e != nil {
		return "port_in_use"
	}
	_ = ln.Close()
	h.child = exec.Command(filepath.Join(h.dir, "wireproxy.exe"), "-c", filepath.Join(h.dir, "profile.conf"))
	h.child.Stdin = nil
	h.child.Stdout = io.Discard
	h.child.Stderr = io.Discard
	hideWindow(h.child)
	if h.child.Start() != nil {
		h.child = nil
		return "engine_error"
	}
	h.release, e = bindLifetime(h.child)
	if e != nil {
		_ = h.child.Process.Kill()
		_ = h.child.Wait()
		h.child = nil
		return "engine_error"
	}
	h.done = make(chan error, 1)
	c, done := h.child, h.done
	go func() { done <- c.Wait() }()
	until := time.Now().Add(3500 * time.Millisecond)
	for time.Now().Before(until) && h.running() {
		conn, e := net.DialTimeout("tcp", bind, 125*time.Millisecond)
		if e == nil {
			_ = conn.Close()
			if h.running() {
				return "listening"
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	h.stop()
	return "engine_error"
}

func loadProfile(path string) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	stat, e := f.Stat()
	if e != nil || !stat.Mode().IsRegular() || stat.Size() > limit {
		return nil, invalid
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil {
		return nil, e
	}
	return profile(b)
}

func run(dir string, args []string, in io.Reader, out io.Writer) int {
	if len(args) == 2 && args[0] == "--import" {
		p, e := loadProfile(args[1])
		if e != nil {
			return 2
		}
		p = append(p, []byte("[Socks5]\nBindAddress = "+bind+"\n")...)
		f, e := os.CreateTemp(dir, "profile-*.tmp")
		if e != nil {
			return 3
		}
		defer os.Remove(f.Name())
		_, we := f.Write(p)
		se := f.Sync()
		ce := f.Close()
		if we != nil || se != nil || ce != nil || os.Rename(f.Name(), filepath.Join(dir, "profile.conf")) != nil {
			return 3
		}
		return 0
	}
	origin, e := bundle.ReadFile("origin.txt")
	if e != nil || len(args) < 1 || args[0] != strings.TrimSpace(string(origin)) {
		return 4
	}
	h := helper{dir: dir}
	defer h.stop()
	for {
		req, e := readMessage(in)
		if e == io.EOF {
			return 0
		}
		if e != nil {
			return 5
		}
		var s string
		switch req.Command {
		case "status":
			s = h.status()
		case "start":
			s = h.start()
		case "stop":
			h.stop()
			s = h.status()
		default:
			s = "unsupported"
		}
		if writeMessage(out, s) != nil {
			return 6
		}
	}
}
func main() {
	exe, e := os.Executable()
	if e != nil {
		os.Exit(7)
	}
	os.Exit(run(filepath.Dir(exe), os.Args[1:], os.Stdin, os.Stdout))
}
