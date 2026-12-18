package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var hostHash string // Set by the reproducible package build.

const packageURL = "https://github.com/windtf/wireproxy/releases/download/v1.1.3/wireproxy_windows_amd64.tar.gz"
const packageHash = "bce041ea9fe0f8a3351301dcbe29cdf6a523bb25cf9c62f17ebb5699a8051d0f"
const name = "com.autoproxy.windows"
const regKey = `HKCU\Software\Google\Chrome\NativeMessagingHosts\com.autoproxy.windows`

func dialog(text string, flags uintptr) uintptr {
	u := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	s, _ := syscall.UTF16PtrFromString(text)
	t, _ := syscall.UTF16PtrFromString("Auto Proxy — Windows Helper")
	value, _, _ := u.Call(0, uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(t)), flags)
	return value
}

type openFileName struct {
	size                                 uint32
	owner, instance                      uintptr
	filter                               *uint16
	custom                               uintptr
	maxCustom, filterIndex               uint32
	file                                 *uint16
	maxFile                              uint32
	titleFile                            uintptr
	maxTitle                             uint32
	initial                              uintptr
	title                                *uint16
	flags                                uint32
	offset, ext                          uint16
	defaultExt                           uintptr
	customData, hook, template, reserved uintptr
	reservedInt, flagsEx                 uint32
}

func choose() string {
	var b [32768]uint16
	filter := syscall.StringToUTF16("WireGuard settings (*.conf)") // constructed multi-string below
	filter = append(filter, syscall.StringToUTF16("*.conf")...)
	filter = append(filter, 0)
	t, _ := syscall.UTF16PtrFromString("공식 사이트에서 발급받은 WireGuard 설정 파일 선택")
	f := openFileName{filter: &filter[0], file: &b[0], maxFile: uint32(len(b)), title: t, flags: 0x1000 | 0x800 | 0x8 | 0x80000}
	f.size = uint32(unsafe.Sizeof(f))
	ok, _, _ := syscall.NewLazyDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&f)))
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(b[:])
}
func run(exe string, args ...string) error {
	c := exec.Command(exe, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c.Run()
}
func executable() ([]byte, error) {
	httpClient := &http.Client{Timeout: 50 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		h := strings.ToLower(r.URL.Hostname())
		if len(via) > 4 || r.URL.Scheme != "https" || !(h == "github.com" || h == "release-assets.githubusercontent.com" || h == "objects.githubusercontent.com") {
			return errors.New("unexpected redirect")
		}
		return nil
	}}
	r, e := httpClient.Get(packageURL)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, errors.New("download status")
	}
	const max = 32 << 20
	b, e := io.ReadAll(io.LimitReader(r.Body, max+1))
	if e != nil || len(b) > max {
		return nil, errors.New("invalid download size")
	}
	sha := sha256.Sum256(b)
	if hex.EncodeToString(sha[:]) != packageHash {
		return nil, errors.New("engine archive checksum")
	}
	gz, e := gzip.NewReader(bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var program []byte
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		if path.Base(h.Name) != "wireproxy.exe" {
			continue
		}
		if h.Typeflag != tar.TypeReg || h.Size < 2 || h.Size > max || program != nil {
			return nil, errors.New("invalid engine file")
		}
		program, e = io.ReadAll(tr)
		if e != nil {
			return nil, e
		}
	}
	if !bytes.HasPrefix(program, []byte("MZ")) {
		return nil, errors.New("engine missing")
	}
	return program, nil
}
func install(settings string) error {
	me, e := os.Executable()
	if e != nil {
		return e
	}
	base := filepath.Dir(me)
	local := os.Getenv("LOCALAPPDATA")
	win := os.Getenv("SystemRoot")
	if !filepath.IsAbs(local) || !filepath.IsAbs(win) || !strings.EqualFold(filepath.Ext(settings), ".conf") {
		return errors.New("environment or file")
	}
	reg := filepath.Join(win, "System32", "reg.exe")
	target := filepath.Join(local, "AutoProxyHelperPreview")
	if _, e = os.Lstat(target); !os.IsNotExist(e) {
		return errors.New("previous preview exists")
	}
	if run(reg, "query", regKey) == nil {
		return errors.New("registered host exists")
	}
	host, e := os.ReadFile(filepath.Join(base, "AutoProxyHost.exe"))
	if e != nil || !bytes.HasPrefix(host, []byte("MZ")) {
		return errors.New("host missing")
	}
	hash := sha256.Sum256(host)
	if len(hostHash) != 64 || hex.EncodeToString(hash[:]) != hostHash {
		return errors.New("host checksum")
	}

	origin, e := os.ReadFile(filepath.Join(base, "origin.txt"))
	if e != nil {
		return e
	}
	const expectedOrigin = "chrome-extension://fopiofaijgpbnppifbifagjlicnnegfi/"
	if strings.TrimSpace(string(origin)) != expectedOrigin {
		return errors.New("wrong extension ID")
	}
	wp, e := executable()
	if e != nil {
		return e
	}
	staging, e := os.MkdirTemp(local, "AutoProxyHelperPreview-install-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(staging)
	hostExe := filepath.Join(staging, "AutoProxyHost.exe")
	if e = os.WriteFile(hostExe, host, 0600); e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(staging, "wireproxy.exe"), wp, 0600); e != nil {
		return e
	}
	if e = run(hostExe, "--import", settings); e != nil {
		return errors.New("invalid settings file")
	}
	if e = run(filepath.Join(staging, "wireproxy.exe"), "-n", "-c", filepath.Join(staging, "profile.conf")); e != nil {
		return errors.New("engine rejected settings")
	}

	manifest, _ := json.Marshal(map[string]any{"name": name, "description": "Auto Proxy Windows Helper preview", "path": filepath.Join(target, "AutoProxyHost.exe"), "type": "stdio", "allowed_origins": []string{expectedOrigin}})
	if e = os.WriteFile(filepath.Join(staging, "host.json"), manifest, 0600); e != nil {
		return e
	}
	if e = os.Rename(staging, target); e != nil {
		return e
	}
	if e = run(reg, "add", regKey, "/ve", "/t", "REG_SZ", "/d", filepath.Join(target, "host.json"), "/f"); e != nil {
		_ = os.RemoveAll(target)
		return errors.New("could not register with Chrome")
	}
	return nil
}
func remove() error {
	local, win := os.Getenv("LOCALAPPDATA"), os.Getenv("SystemRoot")
	if !filepath.IsAbs(local) || !filepath.IsAbs(win) {
		return errors.New("environment")
	}
	target := filepath.Join(local, "AutoProxyHelperPreview")
	raw, e := os.ReadFile(filepath.Join(target, "host.json"))
	if e != nil {
		return e
	}
	var manifest struct {
		Name string
		Path string
	}
	if json.Unmarshal(raw, &manifest) != nil || manifest.Name != name || manifest.Path != filepath.Join(target, "AutoProxyHost.exe") {
		return errors.New("not our manifest")
	}
	reg := filepath.Join(win, "System32", "reg.exe")
	if run(reg, "query", regKey) == nil {
		c := exec.Command(reg, "query", regKey, "/ve")
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		result, e := c.Output()
		// reg.exe text can be encoded in the system code page. If uncertain, do not remove the entry.
		lines := strings.Split(strings.TrimSpace(string(result)), "\n")
		last := strings.TrimSpace(lines[len(lines)-1])
		at := strings.Index(last, "REG_SZ")
		if e != nil || at < 0 || strings.TrimSpace(last[at+6:]) != filepath.Join(target, "host.json") {
			return errors.New("registry mismatch")
		}
		if e = run(reg, "delete", regKey, "/f"); e != nil {
			return e
		}
	}
	// Remove only the named preview files; do not delete an arbitrary directory or the downloaded original.
	for _, f := range []string{"profile.conf", "wireproxy.exe", "AutoProxyHost.exe", "host.json"} {
		if e = os.Remove(filepath.Join(target, f)); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	return os.Remove(target)
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--remove" {
		if dialog("먼저 확장 설정에서 프록시를 끄고 Chrome을 종료하세요. 이 미리보기의 도우미와 저장된 설정 복사본을 제거할까요? Proton에서 다운로드한 원본 파일과 기존 개인판은 건드리지 않습니다.", 0x24) != 6 {
			return
		}
		if remove() != nil {
			dialog("제거를 마치지 못했습니다. 이 미리보기의 Chrome 창을 전부 종료한 뒤 재시도하세요.", 0x10)
			return
		}
		dialog("미리보기 도우미와 로컬 설정 복사본을 제거했습니다.", 0x40)
		return
	}
	if dialog("공식 사이트에서 발급받은 .conf 파일을 한 번 선택합니다. 설치 프로그램은 GitHub의 고정된 WireProxy 파일을 내려받아 해시를 확인하고 현재 Windows 사용자에게만 설치합니다. 파일의 키는 이 PC에만 저장됩니다. 계속할까요?", 0x24) != 6 {
		return
	}
	p := choose()
	if p == "" {
		return
	}
	if e := install(p); e != nil {
		// No supplied file path, process output, or document contents are shown.
		dialog("설치하지 못했습니다. .conf 파일, 네트워크, 기존 미리보기 설치 또는 Chrome 정책을 확인하세요. 프록시 설정은 바꾸지 않았습니다.", 0x10)
		return
	}
	dialog("도우미 등록 완료. Chrome의 오토프록시 설정에서 사이트를 적고 ‘Windows 도우미 연결’을 눌러 주세요.", 0x40)
}
