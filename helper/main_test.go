package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sample() string {
	fake := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	return "[Interface]\nAddress=10.0.0.2/32\nPrivateKey=" + fake + "\nDNS=10.0.0.1\n[Peer]\nPublicKey=" + fake + "\nEndpoint=203.0.113.6:51820\nAllowedIPs=0.0.0.0/0, ::/0\n"
}
func packet(s string) *bytes.Buffer {
	b := bytes.NewBuffer(nil)
	_ = binary.Write(b, binary.LittleEndian, uint32(len(s)))
	b.WriteString(s)
	return b
}
func TestProfileAllowsProtonShapeAndOnlyLoopbackProxy(t *testing.T) {
	d := t.TempDir()
	name := filepath.Join(d, "from-provider.conf")
	if err := os.WriteFile(name, []byte(sample()), 0600); err != nil {
		t.Fatal(err)
	}
	if c := run(d, []string{"--import", name}, bytes.NewReader(nil), io.Discard); c != 0 {
		t.Fatalf("import: %d", c)
	}
	b, e := os.ReadFile(filepath.Join(d, "profile.conf"))
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(b), "[Socks5]\nBindAddress = 127.0.0.1:25487") || !strings.Contains(string(b), "AllowedIPs = 0.0.0.0/0, ::/0") {
		t.Fatal("bad normalized file")
	}
	if x, _ := os.ReadFile(name); string(x) != sample() {
		t.Fatal("original was modified")
	}
}
func TestProfileRejectsUnknownOrUntrustedDirectives(t *testing.T) {
	for _, s := range []string{
		sample() + "\n[Socks5]\nBindAddress=0.0.0.0:42\n",
		strings.Replace(sample(), "DNS=", "PostUp=", 1),
		strings.Replace(sample(), "203.0.113.6", "localhost", 1),
		strings.Replace(sample(), "203.0.113.6", "127.0.0.1", 1),
		strings.Replace(sample(), ":51820", ":99999", 1),
		strings.Replace(sample(), "PrivateKey=", "PrivateKey=invalid", 1),
		sample() + "AllowedIPs=0.0.0.0/0\n",
		sample() + "[Peer]\n",
		strings.Repeat("x", limit+1),
	} {
		if _, e := profile([]byte(s)); e == nil {
			t.Fatal("unsafe profile accepted")
		}
	}
}
func TestInvalidImportDoesNotReplaceConfig(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "profile.conf")
	src := filepath.Join(d, "invalid.conf")
	_ = os.WriteFile(p, []byte("keep"), 0600)
	_ = os.WriteFile(src, []byte("invalid"), 0600)
	if c := run(d, []string{"--import", src}, bytes.NewReader(nil), io.Discard); c != 2 {
		t.Fatal(c)
	}
	b, _ := os.ReadFile(p)
	if string(b) != "keep" {
		t.Fatal("profile replaced")
	}
}
func TestNativeOriginAndRequest(t *testing.T) {
	d := t.TempDir()
	o := bytes.NewBuffer(nil)
	origin, _ := bundle.ReadFile("origin.txt")
	if c := run(d, []string{"chrome-extension://untrusted/"}, packet(`{"command":"status"}`), o); c != 4 || o.Len() != 0 {
		t.Fatal("incorrect origin was accepted")
	}
	if c := run(d, []string{strings.TrimSpace(string(origin))}, packet(`{"command":"status"}`), o); c != 0 {
		t.Fatal(c)
	}
	var n uint32
	_ = binary.Read(o, binary.LittleEndian, &n)
	var r response
	if err := json.Unmarshal(o.Bytes(), &r); err != nil || r.State != "needs_profile" {
		t.Fatal("untruthful first state")
	}
	for _, bad := range []string{`{"command":"start","path":"secret"}`, `{"command":"status"} {}`, strings.Repeat("x", 4097)} {
		if _, e := readMessage(packet(bad)); e == nil {
			t.Fatal("invalid message accepted")
		}
	}
}
