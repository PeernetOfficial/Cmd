/*
File Name:  Main.go
Copyright:  2021 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"fmt"
	"os"
	"uuid"

	"github.com/PeernetOfficial/core"
)

const configFile = "Config.yaml"
const appName = "Peernet Cmd"

var config struct {
	// Warning: These settings are currently overwritten (deleted) when the config file is updated by core.
	// In the future the core package will consider custom config fields.

	// API settings
	APIListen          []string  `yaml:"APIListen"`          // WebListen is in format IP:Port and declares where the web-interface should listen on. IP can also be ommitted to listen on any.
	APIUseSSL          bool      `yaml:"APIUseSSL"`          // Enables SSL.
	APICertificateFile string    `yaml:"APICertificateFile"` // This is the certificate received from the CA. This can also include the intermediate certificate from the CA.
	APICertificateKey  string    `yaml:"APICertificateKey"`  // This is the private key.
	APITimeoutRead     string    `yaml:"APITimeoutRead"`     // The maximum duration for reading the entire request, including the body.
	APITimeoutWrite    string    `yaml:"APITimeoutWrite"`    // The maximum duration before timing out writes of the response. This includes processing time and is therefore the max time any HTTP function may take.
	APIKey             uuid.UUID `yaml:"APIKey"`             // API key. Empty UUID 00000000-0000-0000-0000-000000000000 = not used.
	DebugAPI           bool      `yaml:"DebugAPI"`           // Enables the debug API which allows profiling. Do not enable in production. Only available if compiled with debug tag.

	// Download settings
	DownloadFolder string `yaml:"DownloadFolder"` // Folder that the files of the command download are written to.

	// GeoIP settings
	GeoIPCity string `yaml:"GeoIPCity"` // GeoLite2 City file. The country and the city of an IP address are read from it.
	GeoIPASN  string `yaml:"GeoIPASN"`  // GeoLite2 ASN file. The autonomous system of an IP address and its organization are read from it.
}

func main() {
	userAgent := appName + "/" + core.Version

	filters := &core.Filters{
		DHTSearchStatus:        filterSearchStatus,
		IncomingRequest:        filterIncomingRequest,
		MessageIn:              filterMessageIn,
		MessageOutAnnouncement: filterMessageOutAnnouncement,
		MessageOutResponse:     filterMessageOutResponse,
		MessageOutTraverse:     filterMessageOutTraverse,
		MessageOutPing:         filterMessageOutPing,
		MessageOutPong:         filterMessageOutPong,
		MessageOutSwarm:        filterMessageOutSwarm,
	}

	// The settings of the client that a config file does not name keep the values set here.
	config.DownloadFolder = downloadFolderDefault
	config.GeoIPCity = geoIPCityDefault
	config.GeoIPASN = geoIPASNDefault

	backend, status, err := core.Init(userAgent, configFile, filters, &config)

	if status != core.ExitSuccess {
		switch status {
		case core.ExitErrorLocked:
			fmt.Printf("Another process is running with the config file '%s'.\n", configFile)
		case core.ExitErrorLockFile:
			fmt.Printf("Error locking the file '%s.lock': %s\n", configFile, err.Error())
		case core.ExitErrorConfigAccess:
			fmt.Printf("Unknown error accessing config file '%s': %s\n", configFile, err.Error())
		case core.ExitErrorConfigRead:
			fmt.Printf("Error reading config file '%s': %s\n", configFile, err.Error())
		case core.ExitErrorConfigParse:
			fmt.Printf("Error parsing config file '%s' (make sure it is valid YAML format): %s\n", configFile, err.Error())
		case core.ExitErrorLogInit:
			fmt.Printf("Error opening log file: %s\n", err.Error())
		case core.ExitErrorProxy:
			fmt.Printf("Error connecting to the proxy of the setting 'Proxy' in the config file '%s': %s\n", configFile, err.Error())
		default:
			fmt.Printf("Unknown error %d initializing backend: %s\n", status, err.Error())
		}
		os.Exit(status)
	}

	// The console of the terminal that the client was started in. What core prints for the user is written through it.
	c := newConsole(backend, os.Stdout, terminalStyle(os.Stdout, os.Stdin))
	backend.Stdout.Subscribe(c.output)

	// The GeoIP files are opened once. GeoIP is off if there is a problem with a file.
	var problems []string
	geoIP, problems = geoIPOpen(config.GeoIPCity, config.GeoIPASN, backend.LogError)
	fmt.Fprint(c.output, c.textGeoIPOff(problems))

	apiListen, apiKey, watchPID := parseCmdParams()
	startAPI(backend, apiListen, apiKey)

	go processExitMonitor(backend, watchPID)

	backend.Connect()

	c.run(os.Stdin, nil)
}
