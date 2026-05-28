package proxy

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/elazarl/goproxy"
	"github.com/mohamedsoufellou/choreo/internal/networklog"
)

const (
	DefaultPort = 9082
	caFile      = "studio-proxy-ca.crt"
	caKeyFile   = "studio-proxy-ca.key"
)

// Config holds proxy listener settings.
type Config struct {
	Host string
	Port int
	Dir  string // cert storage dir, defaults to ~/.choreo
}

// Info describes how clients should configure the proxy.
type Info struct {
	Host                string         `json:"host"`
	Port                int            `json:"port"`
	LocalHost           string         `json:"localHost"`
	LocalPort           int            `json:"localPort"`
	CertURL             string         `json:"certUrl"`
	Running             bool           `json:"running"`
	MitmEnabled         bool           `json:"mitmEnabled"`
	SetupHint           string         `json:"setupHint"`
	SimulatorUsesMacNet bool           `json:"simulatorUsesMacNetwork"`
	MacProxy            MacProxyStatus `json:"macProxy"`
	Cert                CertStatus     `json:"cert"`
}

// Server is a local MITM HTTP(S) proxy that logs traffic into a network buffer.
type Server struct {
	cfg    Config
	buffer *networklog.Buffer
	proxy  *goproxy.ProxyHttpServer
	caPath string
	seq    atomic.Int64
	mac    MacProxyManager
}

// New creates a proxy server writing into buf.
func New(buf *networklog.Buffer, cfg Config) (*Server, error) {
	if cfg.Host == "" {
		cfg.Host = "0.0.0.0"
	}
	if cfg.Port == 0 {
		cfg.Port = DefaultPort
	}
	if cfg.Dir == "" {
		home, _ := os.UserHomeDir()
		if home != "" {
			cfg.Dir = filepath.Join(home, ".choreo")
		} else {
			cfg.Dir = "."
		}
	}
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		return nil, err
	}

	s := &Server{cfg: cfg, buffer: buf}
	cert, err := s.loadOrCreateCA()
	if err != nil {
		return nil, err
	}
	goproxy.GoproxyCa = *cert

	s.proxy = goproxy.NewProxyHttpServer()
	s.proxy.Verbose = false
	s.proxy.Logger = noopLogger{}
	s.proxy.OnRequest().HandleConnectFunc(s.onConnect)
	s.proxy.OnRequest().DoFunc(s.onRequest)
	s.proxy.OnResponse().DoFunc(s.onResponse)

	return s, nil
}

// Start listens for proxy traffic in the background.
func (s *Server) Start() error {
	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	go func() {
		_ = http.Serve(ln, s.proxy)
	}()
	return nil
}

// Info returns client configuration details.
func (s *Server) Info() Info {
	localHost := "127.0.0.1"
	if ip := lanIP(); ip != "" {
		localHost = ip
	}
	return Info{
		Host:                localHost,
		Port:                s.cfg.Port,
		LocalHost:           "127.0.0.1",
		LocalPort:           s.cfg.Port,
		CertURL:             "/api/network/proxy/ca.crt",
		Running:             true,
		MitmEnabled:         true,
		SimulatorUsesMacNet: true,
		MacProxy:            s.mac.Status("127.0.0.1", s.cfg.Port),
		Cert:                CertStatusFor(s.caPath),
		SetupHint:           "iOS Simulator has no Wi‑Fi settings — enable the Mac proxy instead.",
	}
}

// EnableMacProxy routes Mac (and iOS Simulator) traffic through this proxy.
func (s *Server) EnableMacProxy() (MacProxyStatus, error) {
	return s.mac.EnableMacSystemProxy("127.0.0.1", s.cfg.Port)
}

// DisableMacProxy restores previous Mac proxy settings.
func (s *Server) DisableMacProxy() error {
	return s.mac.DisableMacSystemProxy()
}

// CertPath returns the generated CA certificate path.
func (s *Server) CertPath() string {
	return s.caPath
}

func (s *Server) onConnect(host string, ctx *goproxy.ProxyCtx) (*goproxy.ConnectAction, string) {
	// CONNECT tunnels are not logged — only decrypted HTTP via onRequest/onResponse
	// appears in the Requests panel. Logging CONNECT produced misleading
	// "Pending HTTPS" rows when MITM decryption failed.
	return goproxy.MitmConnect, host
}

func (s *Server) onRequest(req *http.Request, ctx *goproxy.ProxyCtx) (*http.Request, *http.Response) {
	if req == nil || req.URL == nil {
		return req, nil
	}
	if req.Method == http.MethodConnect {
		return req, nil
	}

	id := s.nextID()
	entry := networklog.Entry{
		ID:             id,
		Method:         req.Method,
		URL:            req.URL.String(),
		ResourceType:   "proxy",
		RequestHeaders: flattenHeader(req.Header),
		StartedAt:      time.Now().UnixMilli(),
	}
	if req.Body != nil {
		body, _ := io.ReadAll(io.LimitReader(req.Body, networklog.MaxBodyBytes))
		_ = req.Body.Close()
		entry.RequestBody = string(body)
		req.Body = io.NopCloser(strings.NewReader(string(body)))
	}
	ctx.UserData = &entry
	return req, nil
}

func (s *Server) onResponse(resp *http.Response, ctx *goproxy.ProxyCtx) *http.Response {
	entry, ok := ctx.UserData.(*networklog.Entry)
	if !ok || entry == nil || resp == nil || resp.Request == nil {
		return resp
	}

	entry.Status = resp.StatusCode
	entry.StatusText = resp.Status
	entry.ResponseHeaders = flattenHeader(resp.Header)
	entry.DurationMs = time.Now().UnixMilli() - entry.StartedAt

	if resp.Body != nil {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, networklog.MaxBodyBytes))
		_ = resp.Body.Close()
		entry.ResponseBody = string(body)
		resp.Body = io.NopCloser(strings.NewReader(string(body)))
	}

	s.buffer.Append(*entry)
	return resp
}

func (s *Server) nextID() string {
	return fmt.Sprintf("proxy-%d", s.seq.Add(1))
}

func flattenHeader(h http.Header) map[string]string {
	if len(h) == 0 {
		return nil
	}
	out := make(map[string]string, len(h))
	for k, vals := range h {
		out[k] = strings.Join(vals, ", ")
	}
	return out
}

type noopLogger struct{}

func (noopLogger) Printf(string, ...any) {}

func (s *Server) loadOrCreateCA() (*tls.Certificate, error) {
	path := filepath.Join(s.cfg.Dir, caFile)
	keyPath := filepath.Join(s.cfg.Dir, caKeyFile)
	s.caPath = path

	if _, err := os.Stat(path); err == nil {
		cert, err := tls.LoadX509KeyPair(path, keyPath)
		if err == nil {
			return &cert, nil
		}
	}

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Choreo Studio Proxy CA", Organization: []string{"Choreo"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &priv.PublicKey, priv)
	if err != nil {
		return nil, err
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})

	if err := os.WriteFile(path, certPEM, 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return nil, err
	}

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, err
	}
	return &cert, nil
}

func lanIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.To4() == nil {
				continue
			}
			return ip.String()
		}
	}
	return ""
}
