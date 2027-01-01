/*
File Name:  Peers.go
Copyright:  2026 Kleissner Ventures Ltd
Author:     Peter Kleissner

The commands peers and peer: the peers of the peer list and of the relayed peer list with one line per peer, and one peer with its connections or its relays.
*/

package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PeernetOfficial/core"
	"github.com/PeernetOfficial/core/protocol"
)

// peerRow is a peer of the peer list or of the relayed peer list as the console prints it.
type peerRow struct {
	publicKey ed25519.PublicKey
	root      bool          // Whether it is a root peer.
	nat       bool          // Whether it is behind a NAT.
	active    bool          // Whether it is active. It is passive otherwise.
	features  uint8         // Feature bit array that the peer reports.
	address   string        // Address of its first active connection. Empty if it has none.
	rtt       time.Duration // Round-trip time. 0 if it is not known.
	seen      time.Duration // Time since the last packet from the peer. Negative if none was received.
	sent      uint64        // Count of packets sent to the peer.
	received  uint64        // Count of packets received from the peer.
	version   uint64        // Version of its blockchain.
	height    uint64        // Height of its blockchain.
	client    string        // User Agent that the peer reports.
	geo       geoRecord     // GeoIP information of the address.

	connections []connectionRow

	relayed bool       // Whether it is a peer of the relayed peer list: it is reached via a relay.
	relays  []relayRow // Relays that a peer of the relayed peer list is reached through, the relay of the last packet first.
}

// relayRow is a relay of a peer of the relayed peer list as the console prints it.
type relayRow struct {
	publicKey ed25519.PublicKey // Peer ID of the relay.
	lastIn    time.Duration     // Time since the last packet from the peer through the relay.
	sent      uint64            // Count of packets sent to the peer through the relay.
	received  uint64            // Count of packets received from the peer through the relay.
}

// connectionRow is a connection to a peer as the console prints it.
type connectionRow struct {
	status       int           // Status of the connection, see core.ConnectionActive.
	adapter      string        // Name of the network adapter.
	local        string        // Listen address that the connection is on.
	remote       string        // Address of the peer.
	rtt          time.Duration // Round-trip time of the last reply. 0 if it is not known.
	lastIn       time.Duration // Time since the last packet from the peer. Negative if none was received.
	lastOut      time.Duration // Time since the last packet to the peer. Negative if none was sent.
	portInternal uint16        // Listen port that the peer reports. 0 if it has reported none yet.
	portExternal uint16        // External port that the peer reports. 0 if the peer does not know it.
	geo          geoRecord     // GeoIP information of the address of the peer.
}

// since returns the time from the moment to now, and a negative time for a moment that is not set.
func since(moment, now time.Time) time.Duration {
	if moment.IsZero() {
		return -1
	}

	return max(now.Sub(moment), 0)
}

// peerRowOf returns the peer as the console prints it at the time now.
func peerRowOf(peer *core.PeerInfo, now time.Time) (row peerRow) {
	row = peerRow{publicKey: peer.PublicKey, root: peer.IsRootPeer, nat: peer.IsBehindNAT(), active: peer.IsActive(), features: peer.Features, rtt: peer.GetRTT(), seen: -1,
		sent: peer.StatsPacketSent, received: peer.StatsPacketReceived, version: peer.BlockchainVersion, height: peer.BlockchainHeight, client: peer.UserAgent}

	for _, connection := range append(peer.GetConnections(true), peer.GetConnections(false)...) {
		listen, _, _, _, _ := connection.Network.GetListen()

		row.connections = append(row.connections, connectionRow{status: connection.Status, adapter: connection.Network.GetAdapterName(), local: listen.String(), remote: addressToA(connection.Address),
			rtt: connection.RoundTripTime, lastIn: since(connection.LastPacketIn, now), lastOut: since(connection.LastPacketOut, now), portInternal: connection.PortInternal, portExternal: connection.PortExternal,
			geo: geoIP.lookup(connection.Address.IP)})
	}

	// The connections of a network adapter stand together, the active ones first.
	sort.SliceStable(row.connections, func(i, j int) bool {
		if row.connections[i].adapter != row.connections[j].adapter {
			return row.connections[i].adapter < row.connections[j].adapter
		}
		return row.connections[i].status < row.connections[j].status
	})

	for _, connection := range row.connections {
		if connection.status == core.ConnectionActive && row.address == "" {
			row.address = connection.remote
			row.geo = connection.geo
		}
		if connection.lastIn >= 0 && (row.seen < 0 || connection.lastIn < row.seen) {
			row.seen = connection.lastIn
		}
	}

	return row
}

// peerRowRelayed returns a peer of the relayed peer list as the console prints it at the time now. relays is its entry in the list: the peer as it is reached via each of its relays, the relay of the last packet first.
// The features, the version and the height of its blockchain are those that arrived through the relay of the last packet. The packets are counted over all relays.
func peerRowRelayed(relays []*core.PeerInfo, now time.Time) (row peerRow) {
	latest := relays[0]
	row = peerRow{publicKey: latest.PublicKey, relayed: true, features: latest.Features, seen: since(latest.RelayLastPacketIn(), now), version: latest.BlockchainVersion, height: latest.BlockchainHeight}

	for _, peer := range relays {
		row.relays = append(row.relays, relayRow{publicKey: peer.Relay().PublicKey, lastIn: since(peer.RelayLastPacketIn(), now), sent: peer.StatsPacketSent, received: peer.StatsPacketReceived})
		row.sent += peer.StatsPacketSent
		row.received += peer.StatsPacketReceived

		if row.client == "" {
			row.client = peer.UserAgent
		}
	}

	return row
}

// textAge returns a time that has passed as text in its highest unit: seconds, minutes, hours below 2 days, and days.
func textAge(age time.Duration) string {
	seconds := int64(age / time.Second)

	switch {
	case seconds < 60:
		return fmt.Sprintf("%ds", seconds)
	case seconds < 60*60:
		return fmt.Sprintf("%dm", seconds/60)
	case seconds < 2*24*60*60:
		return fmt.Sprintf("%dh", seconds/60/60)
	default:
		return fmt.Sprintf("%dd", seconds/60/60/24)
	}
}

// textAgeOrNone returns a time that has passed as text with the text after it, and the text for no value for a negative time.
func (c *console) textAgeOrNone(age time.Duration, after string) string {
	if age < 0 {
		return c.textNone()
	}

	return textAge(age) + after
}

// textRTT returns a round-trip time as text, rounded to the millisecond, and the text for no value if it is not known.
func (c *console) textRTT(rtt time.Duration) string {
	if rtt <= 0 {
		return c.textNone()
	}

	return rtt.Round(time.Millisecond).String()
}

// textOrNone returns the text, and the text for no value for an empty one.
func (c *console) textOrNone(text string) string {
	if text == "" {
		return c.textNone()
	}

	return text
}

// textCut returns the text in at most the count of characters: a longer text is cut, and the sign that it is cut stands at its end.
func (c *console) textCut(text string, count int) string {
	if utf8.RuneCountInString(text) <= count {
		return text
	}

	sign := c.glyph("…", "..")

	return string([]rune(text)[:count-utf8.RuneCountInString(sign)]) + sign
}

// textAS returns an autonomous system as text: AS and its number. It is empty for the number 0, which is no autonomous system.
func textAS(number uint32) string {
	if number == 0 {
		return ""
	}

	return "AS" + strconv.FormatUint(uint64(number), 10)
}

// ispLength is the highest count of characters of an ISP in the peer list.
const ispLength = 24

// textGeoIP returns the GeoIP information of an address as the cells of a line of the command peers: the country, the city, the AS and the ISP.
// The ISP is the organization that the AS belongs to, cut to ispLength characters. The values come from the GeoIP files: no control character of them reaches the output.
func (c *console) textGeoIP(geo *geoRecord) []string {
	return []string{c.textOrNone(textPrintable(geo.country)), c.textOrNone(textPrintable(geo.city)), c.textOrNone(textAS(geo.asNumber)),
		c.textOrNone(c.textCut(textPrintable(geo.organization), ispLength))}
}

// textGeoIPFull returns the GeoIP information of an address as the cells of a line of the command peer: the country, its subdivision, the city, the AS and the ISP with its full name.
// The values come from the GeoIP files: no control character of them reaches the output.
func (c *console) textGeoIPFull(geo *geoRecord) []string {
	return []string{c.textOrNone(textPrintable(geo.country)), c.textOrNone(textPrintable(geo.subdivision)), c.textOrNone(textPrintable(geo.city)), c.textOrNone(textAS(geo.asNumber)),
		c.textOrNone(textPrintable(geo.organization))}
}

// textPeerFlags returns the flags of a peer as letters: R for a root peer, N for one behind a NAT, P for a passive one, T for one that is reached via a relay,
// and for the features that the peer reports F for RELAY_FILE, 4 for IPv4_LISTEN and 6 for IPv6_LISTEN.
func textPeerFlags(row *peerRow) (flags string) {
	if row.root {
		flags += "R"
	}
	if row.nat {
		flags += "N"
	}
	if row.relayed {
		flags += "T"
	} else if !row.active {
		flags += "P"
	}
	if row.features&(1<<protocol.FeatureRelayFile) != 0 {
		flags += "F"
	}
	if row.features&(1<<protocol.FeatureIPv4Listen) != 0 {
		flags += "4"
	}
	if row.features&(1<<protocol.FeatureIPv6Listen) != 0 {
		flags += "6"
	}

	return flags
}

// textFeatures returns the names of the features that are set in a feature bit array, and none if no feature is set.
func textFeatures(features uint8) string {
	var names []string
	if features&(1<<protocol.FeatureIPv4Listen) != 0 {
		names = append(names, "IPv4_LISTEN")
	}
	if features&(1<<protocol.FeatureIPv6Listen) != 0 {
		names = append(names, "IPv6_LISTEN")
	}
	if features&(1<<protocol.FeatureRelayFile) != 0 {
		names = append(names, "RELAY_FILE")
	}
	if len(names) == 0 {
		return "none"
	}

	return strings.Join(names, ", ")
}

// textRelays returns the relays of a peer for the column of the address: the relay of the last packet, and the count of its further relays.
func (c *console) textRelays(relays []relayRow) (text string) {
	if len(relays) == 0 {
		return ""
	}

	text = "via " + c.textPeerShort(relays[0].publicKey)
	if len(relays) > 1 {
		text += fmt.Sprintf(" +%d", len(relays)-1)
	}

	return text
}

// textPeers returns the text of the command peers: the counts of the peers by kind, and a table with one line per peer. A peer that is reached via a relay has its relays in place of an address.
// With GeoIP, each line has the country, the city, the AS and the ISP of its address at its end.
// The User Agent comes from the peer: no control character of it reaches the output.
func (c *console) textPeers(peers []peerRow, withGeoIP bool) (text string) {
	if len(peers) == 0 {
		return "No peers.\n"
	}

	var counts peerCounts
	var rows [][]string

	for n := range peers {
		peer := &peers[n]
		address := peer.address
		if peer.relayed {
			counts.addRelayed()
			address = c.textRelays(peer.relays)
		} else {
			counts.add(peer.root, peer.active, peer.nat)
		}

		if address == "" {
			address = c.textNone()
		}

		row := []string{c.textPeerShort(peer.publicKey), textPeerFlags(peer), address, c.textRTT(peer.rtt), c.textAgeOrNone(peer.seen, ""),
			strconv.FormatUint(peer.sent, 10), strconv.FormatUint(peer.received, 10), strconv.FormatUint(peer.version, 10), strconv.FormatUint(peer.height, 10), textPrintable(peer.client)}
		if withGeoIP {
			row = append(row, c.textGeoIP(&peer.geo)...)
		}

		rows = append(rows, row)
	}

	if counts.total == 1 {
		text = fmt.Sprintf("1 peer: %s\n\n", c.textPeerKinds(counts))
	} else {
		text = fmt.Sprintf("%d peers: %s\n\n", counts.total, c.textPeerKinds(counts))
	}

	head := []string{"Peer ID", "Flags", "Address", "RTT", "Seen", "Sent", "Recv", "Ver", "Height", "Client"}
	if withGeoIP {
		head = append(head, "Country", "City", "AS", "ISP")
	}

	text += c.textTable(head, rows, []int{3, 4, 5, 6, 7, 8}, func(column int, cell string) string {
		switch column {
		case 0:
			return c.colour(colourGrey, cell)
		case 1:
			return strings.NewReplacer("R", c.colour(colourCyan, "R"), "N", c.colour(colourYellow, "N"), "P", c.colour(colourYellow, "P")).Replace(cell)
		}
		return cell
	})

	legend := fmt.Sprintf("%s root peer   %s behind NAT   %s passive   T via relay   F relays files   4 listens on IPv4   6 listens on IPv6", c.colour(colourCyan, "R"), c.colour(colourYellow, "N"), c.colour(colourYellow, "P"))

	return text + "\n" + legend + "\n" + c.colour(colourGrey, "peer <peer> prints one peer with its connections.") + "\n"
}

// textPeer returns the text of the command peer: one peer of the peer list with its connections, or one of the relayed peer list with its relays.
// With GeoIP, each connection has the GeoIP information of the address of the peer.
func (c *console) textPeer(peer *peerRow, withGeoIP bool) (text string) {
	var flags []string
	if peer.root {
		flags = append(flags, "root peer")
	}
	if peer.nat {
		flags = append(flags, "behind NAT")
	}
	if peer.relayed {
		flags = append(flags, "via relay")
	} else if !peer.active {
		flags = append(flags, c.colour(colourYellow, "passive"))
	}
	if len(flags) == 0 {
		flags = []string{"none"}
	}

	text = fmt.Sprintf("Peer ID     %s\n", hex.EncodeToString(peer.publicKey))
	text += fmt.Sprintf("Client      %s\n", textPrintable(peer.client))
	text += fmt.Sprintf("Flags       %s\n", strings.Join(flags, ", "))
	text += fmt.Sprintf("Features    %s\n", textFeatures(peer.features))
	text += fmt.Sprintf("Blockchain  version %d, height %d\n", peer.version, peer.height)
	text += fmt.Sprintf("Packets     %d sent, %d received\n\n", peer.sent, peer.received)

	if peer.relayed {
		return text + c.textRelaysTable(peer.relays)
	}

	if len(peer.connections) == 0 {
		return text + "No connections.\n"
	}

	return text + c.textConnections(peer.connections, withGeoIP)
}

// textRelaysTable returns the table of the relays that a peer is reached through: the time since the last packet from the peer through each, and the packets sent and received through it.
func (c *console) textRelaysTable(relays []relayRow) string {
	var rows [][]string

	for _, relay := range relays {
		rows = append(rows, []string{c.textPeerShort(relay.publicKey), c.textAgeOrNone(relay.lastIn, " ago"), strconv.FormatUint(relay.sent, 10), strconv.FormatUint(relay.received, 10)})
	}

	return c.textTable([]string{"Relay", "Last in", "Sent", "Recv"}, rows, []int{2, 3}, func(column int, cell string) string {
		if column == 0 {
			return c.colour(colourGrey, cell)
		}
		return cell
	})
}

// textConnections returns the table of the connections to a peer. With GeoIP, each line has the country, its subdivision, the city, the AS and the ISP of the address of the peer at its end.
func (c *console) textConnections(connections []connectionRow, withGeoIP bool) string {
	var rows [][]string

	for n := range connections {
		connection := &connections[n]

		ports := c.textNone()
		if connection.portInternal > 0 {
			ports = strconv.Itoa(int(connection.portInternal))
		}
		if connection.portExternal > 0 {
			ports += " / " + strconv.Itoa(int(connection.portExternal))
		} else {
			ports += " / " + c.textNone()
		}

		row := []string{connectionStatusToA(connection.status), connection.adapter, connection.local, connection.remote, c.textRTT(connection.rtt),
			c.textAgeOrNone(connection.lastIn, " ago"), c.textAgeOrNone(connection.lastOut, " ago"), ports}
		if withGeoIP {
			row = append(row, c.textGeoIPFull(&connection.geo)...)
		}

		rows = append(rows, row)
	}

	head := []string{"Status", "Adapter", "Local", "Remote", "RTT", "Last in", "Last out", "Port int / ext"}
	if withGeoIP {
		head = append(head, "Country", "Subdivision", "City", "AS", "ISP")
	}

	return c.textTable(head, rows, []int{4}, func(column int, cell string) string {
		if column != 0 {
			return cell
		}

		switch strings.TrimSpace(cell) {
		case "active":
			return c.colour(colourGreen, cell)
		case "inactive":
			return c.colour(colourYellow, cell)
		}
		return c.colour(colourGrey, cell)
	})
}

// peers prints the peer list, and after it the peers of the relayed peer list.
func (c *console) peers() {
	now := time.Now()

	var rows []peerRow
	for _, peer := range GetPeerlistSorted(c.backend) {
		rows = append(rows, peerRowOf(peer, now))
	}

	relayed := c.backend.PeerlistRelayedGet()
	sort.Slice(relayed, func(i, j int) bool {
		return string(relayed[i][0].PublicKey) > string(relayed[j][0].PublicKey)
	})
	for _, relays := range relayed {
		rows = append(rows, peerRowRelayed(relays, now))
	}

	fmt.Fprint(c.output, c.textPeers(rows, geoIP != nil))
}

// peer prints one peer of the peer list or of the relayed peer list, which the argument names.
func (c *console) peer(argument string) {
	peers := c.backend.PeerlistGet()
	for _, relays := range c.backend.PeerlistRelayedGet() {
		peers = append(peers, relays[0])
	}

	publicKey, valid := c.peerArgument(argument, peers)
	if !valid {
		return
	}

	now := time.Now()

	if peer := c.backend.PeerlistLookup(publicKey); peer != nil {
		row := peerRowOf(peer, now)
		fmt.Fprint(c.output, c.textPeer(&row, geoIP != nil))
	} else if relays := c.backend.PeerlistRelayedLookup(publicKey); len(relays) > 0 {
		row := peerRowRelayed(relays, now)
		fmt.Fprint(c.output, c.textPeer(&row, geoIP != nil))
	} else {
		fmt.Fprintf(c.output, "%s\n", c.colour(colourRed, "The peer is not in the peer list."))
	}
}
