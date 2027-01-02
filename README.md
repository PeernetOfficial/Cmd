# Peernet Command Line Client

**[Download Peernet](https://github.com/PeernetOfficial/Cmd/releases)** for Windows, Linux and macOS.

This is the command line client used for testing, debug and development purposes. It uses the [core library](https://github.com/PeernetOfficial/core). Check the core library for optional settings.

This client can be used as root peer to help speed up discovery of peers and data.

## Compile

Each [release](https://github.com/PeernetOfficial/Cmd/releases) has the executables for Windows, Linux and macOS, and the file `SHA256SUMS` with their hashes.

Download the [latest version of Go](https://golang.org/dl/). To build:

```
go build
```

To reduce the binary size provide the linker switch `-s` which will "Omit the symbol table and debug information". This reduced the Windows binary by 26% in a test. The flag `-trimpath` removes "all file system paths from the resulting executable" which could be considered an information leak.

```
go build -trimpath -ldflags "-s"
```

### Windows Headless Version

To build a headless version (like a typical Windows GUI application) that does not show the command line window use the linker switch `-H=windowsgui`.

```
go build -trimpath -ldflags "-H=windowsgui -s"
```

### Code Signing

In order to sign the executable use the `signtool` that is part of the [Windows SDK](https://developer.microsoft.com/en-us/windows/downloads/windows-sdk/). The exact path to the tool may differ based on the SDK version, but it is something like `C:\Program Files (x86)\Windows Kits\10\bin\10.0.22000.0\x64\signtool`.

```
signtool sign /a /fd SHA256 Cmd.exe
```

## Use

Start it. The console prints the version of the client, its Peer ID, the download folder and the first commands:

```
C:\Peernet\Cmd>Cmd
Peernet Cmd  [VERSION]
Peer ID    [PEER ID]
Downloads  C:\Peernet\Cmd\Downloads

  upload <path>         Share a file
  search <text>         Find files by name
  download <n | URI>    Download search result n, or the file of a peer:// URI

  status                State of the client: peers, transfers, addresses
  help                  All commands
```

A command is entered in one line, with its arguments after it. The command `help` lists every command in three groups: the commands for files, the commands for the network (`status`, `peers`, `peer`, `net`, `chat`) and the debug commands, which start with `debug`.

An argument `<peer>` is a Peer ID, or the first characters of one if they name exactly one peer of the peer list:

```
chat 4a93e8 Hello
```

The short form of a Peer ID that the console prints, like `4a93e81d…`, is taken as it is copied from the output: the dots at the end of the argument are left out.

On a terminal the console prints a prompt in front of the input, with an empty line above it after output, and uses colour and a few Unicode characters, for bars, arrows and shortened Peer IDs. Colour is left out if the environment variable `NO_COLOR` is set. Output that is no terminal, like the `/console` websocket or a file that the output is redirected to, is plain text without a prompt, with ASCII characters in the place of those Unicode characters.

### Status

The command `status` prints the state of the client on one screen: its Peer ID, the time that it runs, the count of peers by kind, the version and the height of its blockchain, the download folder, and the listen addresses with their network adapter and their external address as far as it is known. If files are transferred with other peers, a line has their count and their speed. If a proxy is set, a line has its address.

The command `net` lists the listen addresses with the addresses that multicast and broadcast are sent to, and the network adapters of the operating system with their IP addresses.

### Peers

The command `peers` prints the peer list with one line per peer: the short form of its Peer ID, its flags, the address of its active connection, the round-trip time, the time since its last packet, the packets sent to it and received from it, the version and the height of its blockchain, and its client. The flags F, 4 and 6 are the features that the peer reports: RELAY_FILE, IPv4_LISTEN and IPv6_LISTEN. The peers that are reached via a relay follow those of the peer list and have the flag T: in place of an address, the line has the relay that the last packet from the peer arrived through, and the count of its further relays.

```
4 peers: 2 root, 4 active, 0 passive, 1 behind NAT

Peer ID     Flags  Address               RTT  Seen  Sent  Recv  Ver  Height  Client
4a93e81d..  RF46   [IP]:112             85ms    8s     9    11    0       0  Peernet Root/Alpha 11/2026-12-10
cfcc40cf..  N4     [IP]:41665          358ms    8s     8    10    0       0  Peernet Cmd/Alpha 11/2026-12-10

R root peer   N behind NAT   P passive   T via relay   F relays files   4 listens on IPv4   6 listens on IPv6
```

With the [GeoIP](#geoip) files, each line has four more columns for its address: the country as its 2-letter code, the city, the number of the autonomous system (AS) and the ISP. The ISP is the organization that the AS belongs to, cut at 24 characters. A column has `-` for an address that the files hold no value for, and for a peer that is reached via a relay.

```
Peer ID     Flags  Address       RTT  Seen  Sent  Recv  Ver  Height  Client                            Country  City               AS       ISP
4a93e81d..  RF46   [IP]:112     85ms    8s     9    11    0       0  Peernet Root/Alpha 12/2026-12-28  NL       Amsterdam          AS14061  DigitalOcean, LLC
cfcc40cf..  N4     [IP]:41665  358ms    8s     8    10    0       0  Peernet Cmd/Alpha 12/2026-12-28   DE       Frankfurt am Main  AS16509  Amazon.com, Inc.
```

The command `peer` prints one peer with its full Peer ID, the features that it reports and each of its connections: the status, the network adapter, the local and the remote address, the round-trip time, the time since the last packet in each direction, and the internal and external port that the peer reports. With the [GeoIP](#geoip) files, each connection has the same four columns, with the full name of the ISP, for the address of the peer on that connection. For a peer that is reached via a relay it prints each of its relays in place of the connections: the relay, the time since the last packet from the peer through it, and the packets sent and received through it.

```
peer 4a93
```

The command `chat` sends a text of up to 1164 bytes to a peer and prints that it was sent, or the reason why it was not. A peer outside the peer list is named by its Peer ID and is looked up first.

### Upload

The command `upload` publishes a file on the blockchain of the user. It takes the path of the file, which is the text after the command as it is entered. The path may stand in double quotes:

```
upload C:\Files\My Report.pdf
upload "C:\Files\My Report.pdf"
```

The client stores a copy of the file in the warehouse and adds a file record for it to the blockchain, with the name of the file and the time the file was last modified. The file at the path stays as it is. While the file is stored, a line of progress is printed at every tenth of its size, and at least once a minute.

Once the file record is in the blockchain, the file is shared with other peers, and the command prints the hash of the file and the `peer://` URI of the file record, which the command `download` takes on any peer:

```
upload    Zebrafish handbook 2026 (scan).zip, 1.5 GB
upload     83%  ################----  1.2 GB of 1.5 GB      1.2 GB/s                        Zebrafish handbook 2026 (scan).zip
upload    100%  ####################  1.5 GB in 1.9s        780 MB/s                        Zebrafish handbook 2026 (scan).zip
          hash [HASH]
          peer://[PEER ID]/0/[FILE ID]
```

If the blockchain has a file record of the same file under the same name, the command adds none and prints the URI of that file record. The case of the name is not regarded.

### Search

The command `search` finds files by the keywords of their names. It takes a text, which is the text after the command as it is entered:

```
search zebrafish handbook
```

The keywords of the text are looked up in the network, and the files whose names have every keyword of the text are found. The case of the text is not regarded. Each file is printed when it is found, in one line: its number, its size, its date, the publisher in the short form of its Peer ID, and its name. A line at the end states the count of files found:

```
   #      Size  Date        Publisher   Name
   1    293 KB  2026-03-14  4f2a91c3..  Zebrafish handbook 2026.pdf
search 'zebrafish handbook': 1 file found in 9ms.
```

The number names the file for the commands `download` and `info`. The numbers count on through the searches of a console, and several searches may run at the same time. A console keeps the last 1000 results. The command `info` prints the file record of a result: its hash, its publisher, the block that holds it and its `peer://` URI, which the command `download` takes on any peer:

```
info 1
```

The name of a file is printed as the command `download` writes it. The date is the one that the publisher gave the file, in UTC. A search prints at most 100 files: it is stopped once they are printed.

A peer announces a file under the 5 longest keywords of its name: the text needs at least one of them. A file that was just uploaded is found by other peers once the peer has announced its keywords: after about a minute, and after up to 10 minutes under a keyword that the peer announced before. The blocks that a search requests from other peers are kept in the blockchain cache, see the settings `CacheKeyword` and `CacheKeywordHours`.

### Download

The command `download` downloads a file: the search result of a number, or the file that a `peer://` URI names. The URI names the file by its File ID, or by its folder and file name:

```
download 1
download peer://[PEER ID]/0/[FILE ID]
download peer://[PEER ID]/1/folder/filename
```

The client finds the file record in the blockchain of the publisher and downloads the file from the peers that store it, with up to 5 transfers at the same time. The file is stored in the warehouse, and is shared with other peers from its first fragment on.

A line of progress is printed at every tenth of the file, and at least once a minute: the percent, what is stored, the speed since the line before, the count of peers that send the file, and the time that is left at that speed. The name of the file stands at the end of each line:

```
download  Zebrafish handbook 2026 (scan).zip, 1.5 GB
          hash [HASH]
download   10%  ##------------------  162 MB of 1.5 GB       18 MB/s  1 peer    2m left     Zebrafish handbook 2026 (scan).zip
download   20%  ####----------------  303 MB of 1.5 GB       20 MB/s  1 peer    1m left     Zebrafish handbook 2026 (scan).zip
download  100%  ####################  1.5 GB in 1m 15s       20 MB/s                        Zebrafish handbook 2026 (scan).zip
          C:\Peernet\Cmd\Downloads\Zebrafish handbook 2026 (scan).zip
```

Once the file is whole, it is written to the download folder under the name of its file record. Characters of the name that are not valid in a file name on Windows, Linux or macOS, and control characters, are replaced by `_`. If a file exists in the download folder under that name, the command reports it and ends: the file that exists is kept.

A download that ended before the file was whole prints the percent at which it stopped and the reason. It continues with the fragments that are stored when the command is entered again.

### Transfers

The command `transfers` prints what is transferred with other peers now: the files that are downloaded, the files that are sent to other peers with a line for each transfer, and the transfers of blocks.

```
Downloads
   22%  ####----------------  350 MB of 1.5 GB      4.0 MB/s  2 peers   5m left     Zebrafish handbook 2026 (scan).zip

To other peers
   61%  ############--------  179 KB of 293 KB       90 KB/s  to cfcc40cf..         Zebrafish handbook 2026.pdf

Blocks
  block 14 of blockchain 4a93e81d.., from 4a93e81d.., 1.2 KB
```

The speed of a line is the one of its transfers since they started. A file that is sent has its name if the blockchain of the user has a file record of it, or if it is downloaded at the same time; the short form of its hash stands in its place otherwise.

The command `transfers all` lists each transfer in a line, also the transfers of hash trees and those that ended: its Lite ID, the peer, the file or the blockchain, the range of the data, what was transferred, the speed, the counters of packets, and the status. The peer that sends the data has the count of lost packets, the round-trip time and the congestion window, the peer that receives it has the count of acknowledgments.

## Deployment

This is a quick start for running the client on a Linux device. The binary is cross-compiled on the development machine and copied to the device. It is a single file without dependencies.

The example below deploys to a NanoKVM Pro (ARM64, SSH login as `root`). `192.0.2.10` stands for the IP address of the device. For another device set `GOARCH` according to the output of `uname -m` on the device (`aarch64` = `arm64`, `x86_64` = `amd64`).

### Build for the Device

Linux and macOS:

```
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s" -o peernet
```

Windows PowerShell (the variables stay set for the rest of the PowerShell session):

```
$env:GOOS="linux"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"; go build -trimpath -ldflags "-s" -o peernet
```

### Copy to the Device

```
ssh root@192.0.2.10 "mkdir -p /root/peernet"    # Create the folder. Config.yaml and data/ are created in it on the first run.
scp peernet root@192.0.2.10:/root/peernet/      # Copy the binary.
```

### Run on the Device

```
ssh root@192.0.2.10                             # Log in. All commands below are run on the device.
cd /root/peernet                                # The client uses the files in the current folder.
chmod +x peernet                                # Make the binary executable. Needed once after each copy.
./peernet                                       # Start in the foreground with the console. Ends with the command exit or when the SSH session closes.
nohup ./peernet < /dev/null > output.txt 2>&1 & # Start in the background. Keeps running after the SSH session closes.
pidof peernet                                   # Check if it is running. Prints the process ID.
tail -f output.txt                              # Watch the output of the background process.
tail -f data/log.txt                            # Watch the log file.
pkill -x peernet                                # Terminate it.
```

A client started in the background has no console. It does not start again after a reboot of the device.

### Update

Terminate the client on the device, copy the new binary and start it again. The binary cannot be overwritten while it is running.

## Config

The config filename is hard-coded to `Config.yaml` and is created on the first run. Please see the [core library](https://github.com/PeernetOfficial/core#configuration) for individual settings to change.

The config contains the locations of important files and folders.

```yaml
LogFile:          "data/log.txt"                # Log file. It contains informational and error messages.
BlockchainMain:   "data/blockchain main/"       # Blockchain main stores the end-users blockchain data. It contains meta data of shared files, profile data, and social interactions.
BlockchainGlobal: "data/blockchain global/"     # Blockchain global stores blockchain data from global users.
WarehouseMain:    "data/warehouse main/"        # Warehouse main stores the actual data of files shared by the end-user.
DownloadFolder:   "Downloads"                   # Download folder. The command download writes the files to it.
GeoIPCity:        "data/geoip/GeoLite2-City.mmdb"   # GeoLite2 City file, see GeoIP.
GeoIPASN:         "data/geoip/GeoLite2-ASN.mmdb"    # GeoLite2 ASN file, see GeoIP.
```

### GeoIP

With the GeoLite2 City and the GeoLite2 ASN file of MaxMind, the commands `peers` and `peer` print the country, the city, the autonomous system and the ISP of the address of a peer. Download the two files from [MaxMind](https://dev.maxmind.com/geoip/geolite2-free-geolocation-data/) and put them into the folder `data/geoip`, or set their paths with the settings `GeoIPCity` and `GeoIPASN` in the `Config.yaml`.

The files are read at the start of the client. GeoIP is on if both files are there. If one of them is missing, or is no database of its type, the client prints a line with the file at its start, and GeoIP is off.

With GeoIP, the [web API](#web-api) has the location of a peer, its latitude and longitude, from the GeoLite2 City file.

### Blockchain cache

The blockchain cache holds blocks of the blockchains of other peers. A blockchain is kept for one or more of the reasons below. Each reason is switched on or off in the `Config.yaml`, with the time in hours for which it keeps a blockchain. A time of 0 keeps it without an end. The blocks of a blockchain are deleted when its last reason has ended.

```yaml
CacheRequested:         true          # Keeps a blockchain that the user asked for.
CacheRequestedHours:    720           # Time after the user asked for the blockchain.
CacheNeighbour:         true          # Keeps the blockchains of the peers that this peer is among the 20 closest peers to.
CacheNeighbourHours:    168           # Max time after the peer last reported its blockchain: 24 hours, and 24 hours more for each 24 hours that the blockchain has been kept for the reason.
CacheMet:               false         # Keeps the blockchain of each peer that reports it in a message.
CacheMetHours:          24            # Time after the peer last reported its blockchain.
CacheURI:               true          # Keeps the blocks that are requested to find the file record that a URI names.
CacheURIHours:          168           # Time after a block was last requested for a URI.
CacheKeyword:           true          # Keeps the blocks that are requested for the results of a keyword search.
CacheKeywordHours:      168           # Time after a block was last requested for a keyword search.
```

### Proxy

With the setting `Proxy` in the `Config.yaml`, the client sends and receives all packets through a SOCKS5 proxy, and other peers see the IP address of the proxy. The proxy must support UDP. If the proxy is unreachable, the client does not start. See the [core library](https://github.com/PeernetOfficial/core#proxy) for details.

```yaml
Proxy: "socks5://user:password@127.0.0.1:1080"    # URL of the SOCKS5 proxy. Default not set.
```

## Web API

The web API described in the [core library](https://github.com/PeernetOfficial/core/tree/master/webapi#web-api) is only available if the listen parameter is specified either via command line parameter or via the settings file.

As described in the linked specification, do not expose this API on the internet or local network, it allows sensitive operations such as deleting the private key and access to local files. It shall only be used by local clients on the same machine. Set the listen parameter only to a loopback IP address such as `::1`.

API key authentication enforces the `x-api-key` header in each API request.

### Option 1: Command Line Parameter

Specify the `webapi` parameter with an IP:Port to listen and a random API key (UUID) in `apikey`:

```
Cmd -webapi=[::1]:1234 -apikey=a30c01eb-856c-4b79-bdde-3c56a248f71b
```

Multiple addresses can be specified by separating them with a comma:

```
Cmd -webapi=127.0.0.1:1337,[::1]:1234 -apikey=a30c01eb-856c-4b79-bdde-3c56a248f71b
```

Note that the command line parameter does not support the SSL and timeout settings. The API settings in the config file are ignored in case the command line parameter is specified.

### Option 2: Config File

In the `Config.yaml` specify the below line. The `APIListen` is a list of IP:Port pairs. IPv4 and IPv6 are supported. The SSL and timeout settings are optional. If the timeouts are not specified, they are not used. Valid units for the timeout settings are ms, s, m, h.

API key authentication can be disabled by specifying a null UUID (= `00000000-0000-0000-0000-000000000000`) in the config which may be useful for development purposes, but should never be disabled in production.

```yaml
APIListen:          ["127.0.0.1:112","[::1]:112"]
APIKey:             "a30c01eb-856c-4b79-bdde-3c56a248f71b"

# optional enable SSL
APIUseSSL:          true
APICertificateFile: "certificate.crt"   # Certificate received from the CA. This can also include the intermediate certificate from the CA.
APICertificateKey:  "certificate.key"   # Private Key

# optional timeouts
APITimeoutRead:     "10m"               # The maximum duration for reading the entire request, including the body. In this example 10 minutes.
APITimeoutWrite:    "10m"               # The maximum duration before timing out writes of the response. This includes processing time and is therefore the max time any HTTP function may take.
```

## API Functions

All API functions provided by the core library are described [here](https://github.com/PeernetOfficial/core/tree/master/webapi#available-functions).

In addition, this application also provides these functions:

```
/console                        Websocket to send/receive internal commands
/shutdown                       Graceful shutdown
```

### Console

This provides a websocket to send/receive internal commands in the same way provided via the command line interface. The websocket messages sent to the API are the input texts from the end-user, and the messages received from the API are the text outputs.

This can be useful as internal debug interface in clients.

```
Request:    GET /console
Result:     Upgrade to websocket. The websocket message are texts to read/write.
```

### Shutdown

This gracefully shuts down the application. Actions: 0 = Shutdown.

```
Request:    GET /shutdown?action=[action]
Result:     200 with JSON structure apiShutdownStatus
```

```go
type apiShutdownStatus struct {
	Status int `json:"status"` // Status of the API call. 0 = Success.
}
```

Example request: `http://127.0.0.1:112/shutdown?action=0`

Example response:

```json
{
    "status": 0
}
```

## Error Handling

The application exits in case of the errors listed below and uses the specified exit code. Applications that launch this application can monitor for those exit codes. End users should look into the log file for additional information in case any of these errors occur, although some of them are pre log file initialization.

| Exit Code  | Constant               | Info                                                |
| ---------- | ---------------------- | --------------------------------------------------- |
| 0          | ExitSuccess            | This is actually never used.                        |
| 1          | ExitErrorConfigAccess  | Error accessing the config file.                    |
| 2          | ExitErrorConfigRead    | Error reading the config file.                      |
| 3          | ExitErrorConfigParse   | Error parsing the config file.                      |
| 4          | ExitErrorLogInit       | Error initializing log file.                        |
| 5          | ExitParamWebapiInvalid | Parameter for webapi is invalid.                    |
| 6          | ExitPrivateKeyCorrupt  | Private key is corrupt.                             |
| 7          | ExitPrivateKeyCreate   | Cannot create a new private key.                    |
| 8          | ExitBlockchainCorrupt  | Blockchain is corrupt.                              |
| 9          | ExitGraceful           | Graceful shutdown.                                  |
| 10         | ExitParamApiKeyInvalid | API key parameter is invalid.                       |
| 11         | ExitErrorLocked        | Another process is running with the config file.    |
| 12         | ExitErrorLockFile      | Error opening or locking the lock file.             |
| 13         | ExitErrorProxy         | Error connecting to the proxy.                      |
| 0xC000013A | STATUS_CONTROL_C_EXIT  | The application terminated as a result of a CTRL+C. |

## Windows User Privileges

This application is supposed to run and connect to Peernet on Windows regardless if admin/non-admin and elevated/non-elevated.

The user running the application must have write access to the relevant local files (including the config, log, warehouse folders, blockchain folders).

## Firewall

It is advised to configure any firewalls to explicitly allow any traffic to the application. Users with NATs (typically with home routers) may manually enable port forwarding, although this application supports UPnP.

The Windows Firewall can be configured via the below command-line command (the path needs to be adjusted). Such rule will take "precedence over the default block setting" according to [Microsoft documentation](https://docs.microsoft.com/en-us/windows/security/threat-protection/windows-firewall/best-practices-configuring). This action requires elevated admin rights.

```
netsh advfirewall firewall add rule name="Peernet Cmd" dir=in program="C:\Users\User\Desktop\Peernet\Cmd.exe" profile=any action=allow
```

If such a rule is not set, Windows will open the dialogue "Windows Defender Firewall has blocked some features of this app" (Windows 11). The "Public networks" setting is checked by default, but the "Private networks" is not. Confirming the firewall exception requires admin rights, otherwise Windows create a "block" firewall entry.

* Windows 11: Listening on the default UDP port 112 or a random one (if 112 is already used) is itself not restricted for non-admin users. However, the Windows Firewall may block incoming traffic for non-admin users (see below).

### Impact to firewalled users

As non-admin user, the "Allow access" button opens the User Account Control window which requires an admin login. Failure to provide an admin login (or hiting the Cancel button) creates two inbound "block" rules (one for UDP, another for TCP) in the Windows Firewall based on the executable path for the public profile. The rules block both UDP/TCP traffic on all local/remote ports for any local/remote IP address. The Edge traversal setting is set to "Block edge traversal" which has the description "Prevent applications from receiving unsolicited traffic from the Internet through a NAT edge device".

This effectively means that Windows is likely to block incoming traffic from uncontacted peers. This is overcome via UDP hole punching: a peer sends its first Announcement to a peer that was reported by another peer directly and, at the same time, as Traverse message via the reporting peer.

### Windows Firewall Debugging

The Windows Firewall supports enabling a log file (by default the setting is disabled). This [article](https://www.howtogeek.com/220204/how-to-track-firewall-activity-with-the-windows-firewall-log/) shows how to enable the log. Following is a real log entry generated by the firewall when an external peer fails to contact the local peer due to the Windows Firewall:

| date time           | action | protocol | src-ip          | dst-ip          | src-port | dst-port | size | path    | pid  |
| ------------------- | ------ | -------- | --------------- | --------------- | -------- | -------- | ---- | ------- | ---- |
| 2021-11-16 00:49:08 | DROP   | UDP      | [IPv6 redacted] | [IPv6 redacted] | 112      | 112      | 143  | RECEIVE | 8924 |

### Expert Users

Expert user may manually edit the network listen config settings. Beware that invalid settings will negatively impact connectivity and might result in blacklisting by other peers. Make sure to manually configure any firewalls (including OS firewalls and network devices) according to your settings; only incoming and outgoing UDP traffic on the specified listening port is required for Peernet.
* Static public IP assigned to your network adapter (usually only servers): Set the `Listen` to the fixed public IP:Port. `EnableUPnP` must be false and `PortForward` must be 0.
* Dynamic public IP in home network but manual port forwarding on your router: Set `Listen` to your internal IP:Port from your network adapter that provides the connection to your router. Set `PortForward` to the external port. `EnableUPnP` must be false.
* For any other case, don't touch the default config!

## Integration as Backend

This application can be used as backend for a Peernet client.

### Process Exit Monitor

Use the parameter `-watchpid=[PID]` to specify a process ID to monitor for exit to automatically exit the application.

```
Cmd -watchpid=1234
```

## Debug

### Compile Debug Version

A debug version that exposes multiple endpoints via `/debug` for profiling can be compiled by using the debug tag:

```
go build -tags debug
```

### Use the Profiler

Once started attach the profiler `go tool pprof`. Note that `/debug` endpoints are not excluded from API authentication. If an API key is used, it can be provided via the `&k=` parameter.

```
go tool pprof -http=127.0.0.1:80 Cmd.exe http://127.0.0.1:1337/debug/pprof/heap?k=a30c01eb-856c-4b79-bdde-3c56a248f71b
```

&copy; 2021-2026 Kleissner Ventures Ltd
