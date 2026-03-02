package proxy

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/mikemackintosh/conductor/internal/events"
	"github.com/rs/zerolog/log"
)

// Proxy is an HTTP/HTTPS proxy that intercepts and monitors traffic
type Proxy struct {
	addr     string
	bus      *events.Bus
	ca       *CA
	listener net.Listener

	mu       sync.RWMutex
	sessions map[string]*ProxySession

	// Intercept controls whether to intercept HTTPS traffic
	Intercept bool

	// TargetHosts limits interception to specific hosts (empty = all)
	TargetHosts map[string]bool

	// OnRequest is called for each request (can modify)
	OnRequest func(*http.Request) *http.Request

	// OnResponse is called for each response (can modify)
	OnResponse func(*http.Response) *http.Response
}

// ProxySession tracks a proxied connection
type ProxySession struct {
	ID        string
	Host      string
	StartTime time.Time
	Requests  int
	Bytes     int64
}

// Config holds proxy configuration
type Config struct {
	Address     string
	Bus         *events.Bus
	CA          *CA
	Intercept   bool
	TargetHosts []string
}

// New creates a new proxy
func New(cfg Config) (*Proxy, error) {
	if cfg.Address == "" {
		cfg.Address = "127.0.0.1:18081"
	}

	ca := cfg.CA
	if ca == nil && cfg.Intercept {
		var err error
		ca, err = NewCA()
		if err != nil {
			return nil, fmt.Errorf("failed to create CA: %w", err)
		}
	}

	targetHosts := make(map[string]bool)
	for _, h := range cfg.TargetHosts {
		targetHosts[h] = true
	}

	// Default to intercepting Anthropic and OpenAI
	if len(targetHosts) == 0 {
		targetHosts["api.anthropic.com"] = true
		targetHosts["api.openai.com"] = true
		targetHosts["generativelanguage.googleapis.com"] = true
	}

	return &Proxy{
		addr:        cfg.Address,
		bus:         cfg.Bus,
		ca:          ca,
		sessions:    make(map[string]*ProxySession),
		Intercept:   cfg.Intercept,
		TargetHosts: targetHosts,
	}, nil
}

// Start starts the proxy server
func (p *Proxy) Start() error {
	listener, err := net.Listen("tcp", p.addr)
	if err != nil {
		return err
	}
	p.listener = listener

	log.Info().Str("address", p.addr).Msg("proxy server started")

	for {
		conn, err := listener.Accept()
		if err != nil {
			if strings.Contains(err.Error(), "use of closed network connection") {
				return nil
			}
			log.Error().Err(err).Msg("accept error")
			continue
		}

		go p.handleConnection(conn)
	}
}

// Stop stops the proxy server
func (p *Proxy) Stop() error {
	if p.listener != nil {
		return p.listener.Close()
	}
	return nil
}

// Address returns the proxy address
func (p *Proxy) Address() string {
	return p.addr
}

// handleConnection handles an incoming proxy connection
func (p *Proxy) handleConnection(conn net.Conn) {
	defer conn.Close()

	reader := bufio.NewReader(conn)
	req, err := http.ReadRequest(reader)
	if err != nil {
		log.Debug().Err(err).Msg("failed to read request")
		return
	}

	if req.Method == http.MethodConnect {
		p.handleConnect(conn, req)
	} else {
		p.handleHTTP(conn, req)
	}
}

// handleConnect handles HTTPS CONNECT requests
func (p *Proxy) handleConnect(conn net.Conn, req *http.Request) {
	host := req.Host
	if !strings.Contains(host, ":") {
		host += ":443"
	}

	hostname := strings.Split(host, ":")[0]

	// Check if we should intercept this host
	shouldIntercept := p.Intercept && (len(p.TargetHosts) == 0 || p.TargetHosts[hostname])

	if shouldIntercept && p.ca != nil {
		p.handleConnectIntercept(conn, req, hostname)
	} else {
		p.handleConnectTunnel(conn, req, host)
	}
}

// handleConnectTunnel creates a simple TCP tunnel (no interception)
func (p *Proxy) handleConnectTunnel(conn net.Conn, req *http.Request, host string) {
	targetConn, err := net.DialTimeout("tcp", host, 10*time.Second)
	if err != nil {
		conn.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return
	}
	defer targetConn.Close()

	conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	// Bidirectional copy
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		io.Copy(targetConn, conn)
	}()

	go func() {
		defer wg.Done()
		io.Copy(conn, targetConn)
	}()

	wg.Wait()
}

// handleConnectIntercept performs MITM interception
func (p *Proxy) handleConnectIntercept(conn net.Conn, req *http.Request, hostname string) {
	// Tell client we're ready
	conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	// Generate certificate for this host
	cert, err := p.ca.GetCertificate(hostname)
	if err != nil {
		log.Error().Err(err).Str("host", hostname).Msg("failed to generate certificate")
		return
	}

	// Upgrade to TLS
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{*cert},
	}
	tlsConn := tls.Server(conn, tlsConfig)
	if err := tlsConn.Handshake(); err != nil {
		log.Debug().Err(err).Msg("TLS handshake failed")
		return
	}
	defer tlsConn.Close()

	// Handle requests on this connection
	reader := bufio.NewReader(tlsConn)
	for {
		req, err := http.ReadRequest(reader)
		if err != nil {
			if err != io.EOF {
				log.Debug().Err(err).Msg("failed to read HTTPS request")
			}
			return
		}

		// Set the full URL
		req.URL.Scheme = "https"
		req.URL.Host = hostname

		p.proxyRequest(tlsConn, req, true)
	}
}

// handleHTTP handles plain HTTP requests
func (p *Proxy) handleHTTP(conn net.Conn, req *http.Request) {
	p.proxyRequest(conn, req, false)
}

// proxyRequest forwards a request and handles the response
func (p *Proxy) proxyRequest(conn net.Conn, req *http.Request, isTLS bool) {
	startTime := time.Now()

	// Build target URL
	targetURL := req.URL
	if targetURL.Host == "" {
		targetURL.Host = req.Host
	}
	if targetURL.Scheme == "" {
		if isTLS {
			targetURL.Scheme = "https"
		} else {
			targetURL.Scheme = "http"
		}
	}

	// Read request body
	var reqBody []byte
	if req.Body != nil {
		reqBody, _ = io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(reqBody))
	}

	// Apply request hook
	if p.OnRequest != nil {
		req = p.OnRequest(req)
	}

	// Emit request event
	if p.bus != nil {
		p.emitRequestEvent(req, reqBody)
	}

	// Create outgoing request
	outReq, err := http.NewRequest(req.Method, targetURL.String(), bytes.NewReader(reqBody))
	if err != nil {
		p.sendError(conn, http.StatusBadGateway, "Failed to create request")
		return
	}

	// Copy headers
	for key, values := range req.Header {
		for _, value := range values {
			outReq.Header.Add(key, value)
		}
	}

	// Make request
	client := &http.Client{
		Timeout: 120 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	resp, err := client.Do(outReq)
	if err != nil {
		p.sendError(conn, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()

	// Read response body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		p.sendError(conn, http.StatusBadGateway, "Failed to read response")
		return
	}

	// Decompress if needed for event emission
	decompressedBody := respBody
	if resp.Header.Get("Content-Encoding") == "gzip" {
		if gr, err := gzip.NewReader(bytes.NewReader(respBody)); err == nil {
			decompressedBody, _ = io.ReadAll(gr)
			gr.Close()
		}
	}

	latency := time.Since(startTime)

	// Apply response hook
	if p.OnResponse != nil {
		resp.Body = io.NopCloser(bytes.NewReader(respBody))
		resp = p.OnResponse(resp)
	}

	// Emit response event
	if p.bus != nil {
		p.emitResponseEvent(req, resp, decompressedBody, latency)
	}

	// Send response to client
	resp.Body = io.NopCloser(bytes.NewReader(respBody))
	resp.Write(conn)
}

// emitRequestEvent publishes an API request event
func (p *Proxy) emitRequestEvent(req *http.Request, body []byte) {
	headers := make(map[string]string)
	for key, values := range req.Header {
		// Skip sensitive headers in the event
		lowerKey := strings.ToLower(key)
		if lowerKey == "authorization" || lowerKey == "x-api-key" {
			headers[key] = "[MASKED]"
		} else {
			headers[key] = strings.Join(values, ", ")
		}
	}

	p.bus.PublishNew(events.EventTypeAPIRequest, "", events.APIRequestData{
		Method:      req.Method,
		URL:         req.URL.String(),
		Headers:     headers,
		Body:        string(body),
		ContentType: req.Header.Get("Content-Type"),
	})
}

// emitResponseEvent publishes an API response event
func (p *Proxy) emitResponseEvent(req *http.Request, resp *http.Response, body []byte, latency time.Duration) {
	headers := make(map[string]string)
	for key, values := range resp.Header {
		headers[key] = strings.Join(values, ", ")
	}

	// Try to extract token counts from response
	tokensIn, tokensOut := extractTokenCounts(body, req.URL.Host)

	p.bus.PublishNew(events.EventTypeAPIResponse, "", events.APIResponseData{
		StatusCode: resp.StatusCode,
		Headers:    headers,
		Body:       string(body),
		Latency:    latency,
		TokensIn:   tokensIn,
		TokensOut:  tokensOut,
	})
}

// sendError sends an error response
func (p *Proxy) sendError(conn net.Conn, code int, message string) {
	resp := &http.Response{
		StatusCode: code,
		Status:     http.StatusText(code),
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(message)),
	}
	resp.Header.Set("Content-Type", "text/plain")
	resp.Write(conn)
}

// ProxyURL returns the proxy URL for use in HTTP_PROXY env var
func (p *Proxy) ProxyURL() *url.URL {
	return &url.URL{
		Scheme: "http",
		Host:   p.addr,
	}
}

// CAPath returns the path to the CA certificate (for trusting)
func (p *Proxy) CAPath() string {
	if p.ca != nil {
		return p.ca.CertPath()
	}
	return ""
}
