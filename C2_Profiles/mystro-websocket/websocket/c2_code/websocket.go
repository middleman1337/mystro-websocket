package main

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/middleman1337/mystro-container/logging"
)

type agentMessage struct {
	Data string `json:"data"`
}

type websocketServer struct {
	instance instanceConfig
	client   *http.Client
	upgrader websocket.Upgrader
	lock     sync.Mutex
}

// ReadTimeout is the time a connection may stay silent before it is closed.
const ReadTimeout = 5 * time.Minute

// WriteTimeout is the time a single answer may take to be written.
const WriteTimeout = 30 * time.Second

func newServer(instance instanceConfig) *websocketServer {
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:    10,
		TLSClientConfig: insecureTLS(),
	}
	return &websocketServer{
		instance: instance,
		client:   &http.Client{Transport: transport, Timeout: 30 * time.Second},
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin:     func(r *http.Request) bool { return true },
		},
	}
}

func insecureTLS() *tls.Config {
	return &tls.Config{InsecureSkipVerify: true}
}

func (s *websocketServer) socketPath() string {
	return "/" + strings.TrimPrefix(s.instance.SocketURI, "/")
}

func (s *websocketServer) isAgentPath(path string) bool {
	if len(s.instance.AgentPaths) == 0 {
		return path == s.socketPath()
	}
	for _, candidate := range s.instance.AgentPaths {
		if candidate == path {
			return true
		}
	}
	return false
}

func (s *websocketServer) userAgentAllowed(r *http.Request) bool {
	if len(s.instance.AllowedUserAgents) == 0 {
		return true
	}
	agent := r.Header.Get("User-Agent")
	for _, candidate := range s.instance.AllowedUserAgents {
		if candidate == agent {
			return true
		}
	}
	return strings.HasPrefix(agent, "Mozilla/5.0")
}

func (s *websocketServer) setServerHeaders(w http.ResponseWriter) {
	for name, value := range s.instance.ServerHeaders {
		if text, ok := value.(string); ok {
			w.Header().Set(name, text)
		}
	}
}

func (s *websocketServer) serveDecoy(w http.ResponseWriter, r *http.Request) {
	s.setServerHeaders(w)
	page := s.instance.DecoyPage
	if page == "" {
		page = "decoy.html"
	}
	body, err := os.ReadFile(page)
	if err != nil {
		w.WriteHeader(s.instance.DecoyStatusCode)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(s.instance.DecoyStatusCode)
	w.Write(body)
}

func (s *websocketServer) serveFile(w http.ResponseWriter, r *http.Request, file hostedFile) {
	mythicServerHost := os.Getenv("MYTHIC_SERVER_HOST")
	mythicServerPort := os.Getenv("MYTHIC_SERVER_PORT")
	director := func(req *http.Request) {
		if s.instance.ForwardClientHeader {
			req.Header.Set("X-forwarded-user-agent", req.Header.Get("User-Agent"))
			req.Header.Set("x-forwarded-url", req.URL.RequestURI())
		}
		if s.instance.UserAgent != "" {
			req.Header.Set("User-Agent", s.instance.UserAgent)
		}
		req.Header.Set("mythic", s.instance.ProfileHeader)
		req.Header.Set("Authorization", "Bearer: "+file.DownloadToken)
		req.URL.Scheme = "http"
		req.URL.Host = fmt.Sprintf("%s:%s", mythicServerHost, mythicServerPort)
		req.Host = fmt.Sprintf("%s:%s", mythicServerHost, mythicServerPort)
		req.URL.Path = "/direct/download/" + file.AgentFileID
	}
	proxy := &httputil.ReverseProxy{Director: director}
	proxy.ServeHTTP(w, r)
}

func (s *websocketServer) postToMythic(payload []byte) []byte {
	mythicServerHost := os.Getenv("MYTHIC_SERVER_HOST")
	mythicServerPort := os.Getenv("MYTHIC_SERVER_PORT")
	url := fmt.Sprintf("http://%s:%s/agent_message", mythicServerHost, mythicServerPort)
	request, err := http.NewRequest("POST", url, bytes.NewBuffer(payload))
	if err != nil {
		logging.LogError(err, "Failed to create the request to the team server")
		return nil
	}
	if s.instance.ForwardClientHeader {
		request.Header.Set("X-forwarded-user-agent", s.instance.UserAgent)
	}
	if s.instance.UserAgent != "" {
		request.Header.Set("User-Agent", s.instance.UserAgent)
	}
	request.Header.Set("mythic", s.instance.ProfileHeader)
	request.Header.Set("Content-Type", "application/octet-stream")
	request.ContentLength = int64(len(payload))
	response, err := s.client.Do(request)
	if err != nil {
		logging.LogError(err, "Failed to send the agent message to the team server")
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		logging.LogError(nil, "The team server did not accept the agent message", "status", response.StatusCode)
		return nil
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		logging.LogError(err, "Failed to read the answer of the team server")
		return nil
	}
	return body
}

func (s *websocketServer) handleSocket(w http.ResponseWriter, r *http.Request) {
	if !s.userAgentAllowed(r) {
		s.serveDecoy(w, r)
		return
	}
	connection, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		logging.LogError(err, "Failed to upgrade the websocket connection")
		return
	}
	defer connection.Close()
	connection.SetReadLimit(int64(s.instance.MaxMessageBytes))
	for {
		// a connection that goes quiet keeps a goroutine of the profile
		// busy, so the read is bounded
		if err := connection.SetReadDeadline(time.Now().Add(ReadTimeout)); err != nil {
			return
		}
		if err := connection.SetWriteDeadline(time.Now().Add(WriteTimeout)); err != nil {
			return
		}
		message := agentMessage{}
		if err := connection.ReadJSON(&message); err != nil {
			return
		}
		answer := s.postToMythic([]byte(message.Data))
		reply := agentMessage{}
		if len(answer) > 0 {
			reply.Data = string(answer)
		}
		if err := connection.WriteJSON(reply); err != nil {
			return
		}
	}
}

func (s *websocketServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.isAgentPath(r.URL.Path) {
		if websocket.IsWebSocketUpgrade(r) {
			s.handleSocket(w, r)
			return
		}
		s.serveDecoy(w, r)
		return
	}
	if file, ok := s.instance.PayloadHostPaths[r.URL.Path]; ok {
		s.serveFile(w, r, file)
		return
	}
	s.serveDecoy(w, r)
}

func (s *websocketServer) Run() {
	address := fmt.Sprintf("%s:%d", s.instance.BindIP, s.instance.Port)
	mux := http.NewServeMux()
	mux.Handle("/", s)
	server := &http.Server{
		Addr:              address,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	if s.instance.UseSSL {
		logging.LogInfo("Serving websockets with tls", "address", address, "path", s.socketPath())
		if err := server.ListenAndServeTLS(s.instance.CertPath, s.instance.KeyPath); err != nil {
			logging.LogError(err, "Failed to serve websockets with tls")
		}
		return
	}
	logging.LogInfo("Serving websockets", "address", address, "path", s.socketPath())
	if err := server.ListenAndServe(); err != nil {
		logging.LogError(err, "Failed to serve websockets")
	}
}
