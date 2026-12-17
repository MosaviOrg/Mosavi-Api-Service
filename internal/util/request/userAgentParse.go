package request

import "strings"

// UserAgentInfo defines the struct that holds the parsed UA information
type UserAgentInfo struct {
	Version     string `json:"version"`
	Build       string `json:"build"`
	OS          string `json:"os"`
	OSVersion   string `json:"os_version"`
	Device      string `json:"device"`
	Resolution  string `json:"resolution"`
	Env         string `json:"env"`
	Language    string `json:"language"`
	AppName     string `json:"app_name"`
	BuildConfig string `json:"build_config"`
}

// ParseUserAgent parses the custom User-Agent string
func ParseUserAgent(ua string) (*UserAgentInfo, error) {
	// Initialize the result object
	uaInfo := &UserAgentInfo{}

	// Split the User-Agent string
	parts := strings.Split(ua, " ")

	// Iterate over the split parts and parse the key-value pairs
	for _, part := range parts {
		if strings.Contains(part, "/") {
			kv := strings.SplitN(part, "/", 2)
			if len(kv) == 2 {
				key := kv[0]
				value := kv[1]

				// Fill the uaInfo object according to the key name
				switch key {
				case "Version":
					uaInfo.Version = value
				case "Build":
					uaInfo.Build = value
				case "OS":
					uaInfo.OS = value
				case "OSVersion":
					uaInfo.OSVersion = value
				case "Device":
					uaInfo.Device = value
				case "Resolution":
					uaInfo.Resolution = value
				case "Env":
					uaInfo.Env = value
				case "Language":
					uaInfo.Language = value
				case "AppName":
					uaInfo.AppName = value
				case "BuildConfig":
					uaInfo.BuildConfig = value
				}
			}
		}
	}

	return uaInfo, nil
}
