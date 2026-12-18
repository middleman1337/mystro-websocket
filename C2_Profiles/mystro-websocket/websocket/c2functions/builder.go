package c2functions

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	c2structs "github.com/middleman1337/mystro-container/c2_structs"
	"github.com/middleman1337/mystro-container/logging"
)

type config struct {
	Instances []instanceConfig `json:"instances"`
}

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

func getC2JsonConfig() (*config, error) {
	currentConfig := config{}
	configBytes, err := os.ReadFile(filepath.Join(".", "websocket", "c2_code", "config.json"))
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(configBytes, &currentConfig); err != nil {
		logging.LogError(err, "Failed to unmarshal config bytes")
		return nil, err
	}
	for i := range currentConfig.Instances {
		if currentConfig.Instances[i].DecoyStatusCode == 0 {
			currentConfig.Instances[i].DecoyStatusCode = 404
		}
		if currentConfig.Instances[i].MaxMessageBytes <= 0 {
			currentConfig.Instances[i].MaxMessageBytes = 4 << 20
		}
		if currentConfig.Instances[i].ProfileHeader == "" {
			currentConfig.Instances[i].ProfileHeader = "mystro-websocket"
		}
	}
	return &currentConfig, nil
}

func writeC2JsonConfig(cfg *config) error {
	jsonBytes, err := json.MarshalIndent(*cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(".", "websocket", "c2_code", "config.json"), jsonBytes, 644)
}

const version = "1.0.0"

var websocketc2definition = c2structs.C2Profile{
	Name:           "mystro-websocket",
	Author:         "@xorrior",
	Description:    fmt.Sprintf("Websocket C2 with poll tasking, hardened for the MYSTRO estate"),
	IsP2p:          false,
	IsServerRouted: true,
	SemVer:           version,
	ServerBinaryPath: filepath.Join(".", "websocket", "c2_code", "mythic_websocket_server"),
	ServerFolderPath: filepath.Join(".", "websocket", "c2_code"),
	ConfigCheckFunction: func(ctx context.Context, message c2structs.C2ConfigCheckMessage) c2structs.C2ConfigCheckMessageResponse {
		response := c2structs.C2ConfigCheckMessageResponse{
			Success: true,
			Message: fmt.Sprintf("Called config check\n%v", message),
		}
		suppliedHost, err := message.GetStringArg("callback_host")
		if err != nil {
			response.Success = false
			response.Error = "Failed to get callback_host attribute"
			return response
		}
		suppliedPort, err := message.GetNumberArg("callback_port")
		if err != nil {
			response.Success = false
			response.Error = "Failed to get callback_port attribute"
			return response
		}
		currentConfig, err := getC2JsonConfig()
		if err != nil {
			response.Success = false
			response.Error = err.Error()
			return response
		}
		parameterPort := int(suppliedPort)
		parameterHost := suppliedHost
		usesTLS := strings.HasPrefix(strings.ToLower(parameterHost), "wss://")
		for _, instance := range currentConfig.Instances {
			edgePort := instance.EdgePort
			if edgePort == 0 {
				edgePort = 443
			}
			direct := parameterPort == instance.Port
			throughEdge := parameterPort == edgePort
			if !direct && !throughEdge {
				continue
			}
			if direct {
				if usesTLS && !instance.UseSSL {
					response.Error = fmt.Sprintf("The callback host %s uses tls, but the profile container serves plain websockets on port %d. The edge has to terminate the tls for the agent.", parameterHost, instance.Port)
					response.Success = false
					return response
				}
				if !usesTLS && instance.UseSSL {
					response.Error = fmt.Sprintf("The callback host %s does not use tls, but the profile container serves tls websockets on port %d.", parameterHost, instance.Port)
					response.Success = false
					return response
				}
				response.Message += fmt.Sprintf("\nThe profile serves websockets on %s:%d under /%s", instance.BindIP, instance.Port, instance.SocketURI)
				return response
			}
			if !usesTLS {
				response.Error = fmt.Sprintf("The edge serves tls on port %d, so the agent has to use wss:// for %s", edgePort, parameterHost)
				response.Success = false
				return response
			}
			response.Message += fmt.Sprintf("\nThe edge terminates the tls on port %d and forwards the upgrade to the profile on %s:%d under /%s", edgePort, instance.BindIP, instance.Port, instance.SocketURI)
			return response
		}
		response.Success = false
		response.Error = fmt.Sprintf("The profile container does not serve port %d, the agent would not reach it", parameterPort)
		return response
	},
	HostFileFunction: func(ctx context.Context, message c2structs.C2HostFilesMessage) c2structs.C2HostFilesMessageResponse {
		response := c2structs.C2HostFilesMessageResponse{
			Success: true,
			Results: make([]c2structs.C2HostFileMessageResponse, 0, len(message.Files)),
		}
		c2Config, err := getC2JsonConfig()
		if err != nil {
			return c2structs.C2HostFilesMessageResponse{
				Success: false,
				Error:   err.Error(),
			}
		}
		for _, file := range message.Files {
			fileResponse := c2structs.C2HostFileMessageResponse{
				AgentFileID: file.AgentFileID,
				HostURL:     file.HostURL,
				Success:     true,
			}
			for i := range c2Config.Instances {
				if c2Config.Instances[i].PayloadHostPaths == nil {
					c2Config.Instances[i].PayloadHostPaths = make(map[string]hostedFile)
				}
				if file.Remove {
					delete(c2Config.Instances[i].PayloadHostPaths, file.HostURL)
				} else {
					c2Config.Instances[i].PayloadHostPaths[file.HostURL] = hostedFile{
						AgentFileID:   file.AgentFileID,
						DownloadToken: file.DownloadToken,
					}
				}
			}
			response.Results = append(response.Results, fileResponse)
		}
		if err = writeC2JsonConfig(c2Config); err != nil {
			response.Success = false
			response.Error = err.Error()
			for i := range response.Results {
				response.Results[i].Success = false
				response.Results[i].Error = err.Error()
			}
			return response
		}
		response.RestartInternalServer = true
		return response
	},
}

var websocketc2parameters = []c2structs.C2Parameter{
	{
		Name:          "callback_host",
		Description:   "Callback Host",
		DefaultValue:  "wss://domain.com",
		ParameterType: c2structs.C2_PARAMETER_TYPE_STRING,
		Required:      true,
		VerifierRegex: "^(ws|wss):\\/\\/[^\\/:]*$",
	},
	{
		Name:          "callback_port",
		Description:   "Callback Port",
		DefaultValue:  443,
		ParameterType: c2structs.C2_PARAMETER_TYPE_NUMBER,
		Required:      false,
		VerifierRegex: "^[0-9]+$",
	},
	{
		Name:          "ENDPOINT_REPLACE",
		Description:   "Websocket endpoint",
		DefaultValue:  "socket",
		ParameterType: c2structs.C2_PARAMETER_TYPE_STRING,
		Required:      false,
	},
	{
		Name:          "USER_AGENT",
		Description:   "User Agent",
		DefaultValue:  "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
		ParameterType: c2structs.C2_PARAMETER_TYPE_STRING,
		Required:      false,
	},
	{
		Name:          "domain_front",
		Description:   "Host header value for domain fronting",
		DefaultValue:  "",
		ParameterType: c2structs.C2_PARAMETER_TYPE_STRING,
		Required:      false,
	},
	{
		Name:          "tasking_type",
		Description:   "'Poll' for tasking at an interval",
		DefaultValue:  "Poll",
		ParameterType: c2structs.C2_PARAMETER_TYPE_CHOOSE_ONE,
		Required:      false,
		Choices:       []string{"Poll"},
	},
	{
		Name:          "AESPSK",
		Description:   "Encryption Type",
		DefaultValue:  "aes256_hmac",
		ParameterType: c2structs.C2_PARAMETER_TYPE_CHOOSE_ONE,
		Required:      false,
		IsCryptoType:  true,
		Choices: []string{
			"aes256_hmac",
			"none",
		},
	},
	{
		Name:          "encrypted_exchange_check",
		Description:   "Perform Key Exchange",
		DefaultValue:  true,
		ParameterType: c2structs.C2_PARAMETER_TYPE_BOOLEAN,
		Required:      false,
	},
	{
		Name:          "callback_interval",
		Description:   "Callback Interval in seconds",
		DefaultValue:  20,
		ParameterType: c2structs.C2_PARAMETER_TYPE_NUMBER,
		Required:      false,
		VerifierRegex: "^[0-9]+$",
	},
	{
		Name:          "callback_jitter",
		Description:   "Callback Jitter in percent",
		DefaultValue:  23,
		ParameterType: c2structs.C2_PARAMETER_TYPE_NUMBER,
		Required:      false,
		VerifierRegex: "^[0-9]+$",
	},
	{
		Name:          "killdate",
		Description:   "Kill Date",
		DefaultValue:  365,
		ParameterType: c2structs.C2_PARAMETER_TYPE_DATE,
		Required:      false,
	},
}

func Initialize() {
	c2structs.AllC2Data.Get("mystro-websocket").AddC2Definition(websocketc2definition)
	c2structs.AllC2Data.Get("mystro-websocket").AddIcon(filepath.Join(".", "mystro-websocket.svg"))
	c2structs.AllC2Data.Get("mystro-websocket").AddParameters(websocketc2parameters)
}
