package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/middleman1337/mystro-container/logging"
)

type hostedFile struct {
	AgentFileID   string `json:"agent_file_id"`
	DownloadToken string `json:"download_token"`
}

type instanceConfig struct {
	Port                int                    `json:"port"`
	BindIP              string                 `json:"bind_ip"`
	SocketURI           string                 `json:"socket_uri"`
	Debug               bool                   `json:"debug"`
	UseSSL              bool                   `json:"use_ssl"`
	EdgePort            int                    `json:"edge_port"`
	KeyPath             string                 `json:"key_path"`
	CertPath            string                 `json:"cert_path"`
	DecoyPage           string                 `json:"decoy_page"`
	DecoyStatusCode     int                    `json:"decoy_status_code"`
	AgentPaths          []string               `json:"agent_paths"`
	AllowedUserAgents   []string               `json:"allowed_user_agents"`
	MaxMessageBytes     int                    `json:"max_message_bytes"`
	ForwardClientHeader bool                   `json:"forward_client_headers"`
	UserAgent           string                 `json:"user_agent"`
	ProfileHeader       string                 `json:"profile_header"`
	PayloadHostPaths    map[string]hostedFile  `json:"payloads"`
	ServerHeaders       map[string]interface{} `json:"server_headers"`
}

type serverConfig struct {
	Instances []instanceConfig `json:"instances"`
}

var config serverConfig

func loadConfig() error {
	configBytes, err := os.ReadFile(filepath.Join(".", "config.json"))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(configBytes, &config); err != nil {
		logging.LogError(err, "Failed to unmarshal config bytes")
		return err
	}
	for i := range config.Instances {
		instance := &config.Instances[i]
		if instance.BindIP == "" {
			instance.BindIP = "127.0.0.1"
		}
		if instance.DecoyStatusCode == 0 {
			instance.DecoyStatusCode = 404
		}
		if instance.MaxMessageBytes <= 0 {
			instance.MaxMessageBytes = 4 << 20
		}
		if instance.EdgePort == 0 {
			instance.EdgePort = 443
		}
		if instance.ProfileHeader == "" {
			instance.ProfileHeader = "mystro-websocket"
		}
	}
	return nil
}
