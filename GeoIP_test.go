/*
File Name:  GeoIP_test.go
Copyright:  2027 Kleissner Ventures Ltd
Author:     Peter Kleissner
*/

package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// testMMDBRaw is a value of a test database that is written as the bytes that it is.
type testMMDBRaw []byte

// testMMDB returns a database in the MaxMind DB format, as the GeoIP files are: the type of the database, and the record of each network in CIDR notation.
// The search tree is the one of IPv6 with records of 24 bits. An IPv4 network stands at ::/96 of it.
func testMMDB(databaseType string, records map[string]any) (file []byte) {
	// The nodes of the search tree with their two records: 0 is no record, a positive value the node of that number, a negative one the data of a network.
	nodes := [][2]int{{}}
	var data []byte

	var networks []string
	for network := range records {
		networks = append(networks, network)
	}
	sort.Strings(networks)

	for _, network := range networks {
		_, ipNet, err := net.ParseCIDR(network)
		if err != nil {
			panic(err)
		}

		ip := ipNet.IP.To16()
		ones, bits := ipNet.Mask.Size()
		if bits == 32 {
			ip = append(make([]byte, 12), ipNet.IP.To4()...)
			ones += 96
		}

		offset := len(data)
		data = testMMDBValue(data, records[network])

		node := 0
		for bit := 0; bit < ones; bit++ {
			side := int(ip[bit/8]>>(7-bit%8)) & 1

			if bit == ones-1 {
				nodes[node][side] = -(offset + 1)
			} else {
				if nodes[node][side] == 0 {
					nodes = append(nodes, [2]int{})
					nodes[node][side] = len(nodes) - 1
				}
				node = nodes[node][side]
			}
		}
	}

	// A record of the tree is the number of a node, the count of nodes for no data, or the count of nodes + 16 + the offset of the data.
	for _, node := range nodes {
		for _, record := range node {
			value := len(nodes)
			if record > 0 {
				value = record
			} else if record < 0 {
				value = len(nodes) + 16 + (-record - 1)
			}
			file = append(file, byte(value>>16), byte(value>>8), byte(value))
		}
	}

	file = append(file, make([]byte, 16)...)
	file = append(file, data...)
	file = append(file, "\xAB\xCD\xEFMaxMind.com"...)

	return testMMDBValue(file, map[string]any{
		"binary_format_major_version": uint16(2),
		"binary_format_minor_version": uint16(0),
		"build_epoch":                 uint64(1798761600),
		"database_type":               databaseType,
		"description":                 map[string]any{"en": "Test database"},
		"ip_version":                  uint16(6),
		"languages":                   []any{"en"},
		"node_count":                  uint32(len(nodes)),
		"record_size":                 uint16(24),
	})
}

// testMMDBValue appends a value in the encoding of the data of the MaxMind DB format: a text, a number, a list or a map of values.
func testMMDBValue(data []byte, value any) []byte {
	// control appends the control bytes of a value: its type and its size. A size of 29 to 284 is the size 29 and one more byte.
	control := func(dataType, size int) {
		var more []byte
		if size >= 285 {
			panic("size of a value")
		} else if size >= 29 {
			more, size = []byte{byte(size - 29)}, 29
		}

		if dataType > 7 {
			data = append(data, byte(size), byte(dataType-7))
		} else {
			data = append(data, byte(dataType<<5|size))
		}
		data = append(data, more...)
	}

	switch v := value.(type) {
	case testMMDBRaw:
		data = append(data, v...)
	case string:
		control(2, len(v))
		data = append(data, v...)
	case float64:
		control(3, 8)
		data = binary.BigEndian.AppendUint64(data, math.Float64bits(v))
	case uint16:
		control(5, 2)
		data = binary.BigEndian.AppendUint16(data, v)
	case uint32:
		control(6, 4)
		data = binary.BigEndian.AppendUint32(data, v)
	case uint64:
		control(9, 8)
		data = binary.BigEndian.AppendUint64(data, v)
	case []any:
		control(11, len(v))
		for _, item := range v {
			data = testMMDBValue(data, item)
		}
	case map[string]any:
		control(7, len(v))

		var keys []string
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)

		for _, key := range keys {
			data = testMMDBValue(testMMDBValue(data, key), v[key])
		}
	default:
		panic(fmt.Sprintf("type %T of a value", value))
	}

	return data
}

// testGeoIPCity and testGeoIPASN return the GeoIP files of the tests: a few networks of the addresses for documentation.
func testGeoIPCity() []byte {
	return testMMDB("GeoLite2-City", map[string]any{
		"192.0.2.0/24": map[string]any{
			"city":         map[string]any{"geoname_id": uint32(2759794), "names": map[string]any{"de": "Amsterdam (de)", "en": "Amsterdam"}},
			"country":      map[string]any{"iso_code": "NL", "names": map[string]any{"en": "The Netherlands"}},
			"location":     map[string]any{"latitude": 52.3759, "longitude": 4.8975},
			"subdivisions": []any{map[string]any{"iso_code": "NH", "names": map[string]any{"en": "North Holland"}}},
		},
		"198.51.100.0/25": map[string]any{
			"country": map[string]any{"iso_code": "DE", "names": map[string]any{"en": "Germany"}},
		},
		"203.0.113.0/24": map[string]any{
			"registered_country": map[string]any{"iso_code": "AU", "names": map[string]any{"en": "Australia"}},
		},
		"2001:db8::/32": map[string]any{
			"city":    map[string]any{"names": map[string]any{"en": "Zürich"}},
			"country": map[string]any{"iso_code": "CH", "names": map[string]any{"en": "Switzerland"}},
			"subdivisions": []any{
				map[string]any{"iso_code": "ZH", "names": map[string]any{"de": "Zürich (de)", "en": "Zurich"}},
				map[string]any{"iso_code": "112", "names": map[string]any{"en": "Zurich District"}},
			},
		},
	})
}

func testGeoIPASN() []byte {
	return testMMDB("GeoLite2-ASN", map[string]any{
		"192.0.2.0/24":   map[string]any{"autonomous_system_number": uint32(64496), "autonomous_system_organization": "Example Network B.V."},
		"203.0.113.0/24": map[string]any{"autonomous_system_number": uint32(64511), "autonomous_system_organization": "Example Telecommunications Holding B.V."},
		"2001:db8::/32":  map[string]any{"autonomous_system_number": uint32(4200000000), "autonomous_system_organization": "Example Carrier AG"},
	})
}

// testGeoIPOpen writes the two files into a folder of the test and opens them. A file that is nil is not written. It returns the paths of the files as well, and the messages that were written to the log.
func testGeoIPOpen(t *testing.T, city, asn []byte) (files *geoIPFiles, problems []string, fileCity, fileASN string, logged *[]string) {
	t.Helper()

	folder := t.TempDir()
	fileCity, fileASN = filepath.Join(folder, "City.mmdb"), filepath.Join(folder, "ASN.mmdb")

	for file, content := range map[string][]byte{fileCity: city, fileASN: asn} {
		if content != nil {
			if err := os.WriteFile(file, content, 0666); err != nil {
				t.Fatal(err)
			}
		}
	}

	logged = new([]string)
	files, problems = geoIPOpen(fileCity, fileASN, func(function, format string, v ...interface{}) {
		*logged = append(*logged, "["+function+"] "+fmt.Sprintf(format, v...))
	})

	return files, problems, fileCity, fileASN, logged
}

// TestGeoIPOpen tests the opening of the two GeoIP files. GeoIP is on if both are a database of their type. It is off without a problem if none of them is there.
// A file that is missing while the other one is there is a problem, and so is each file that is no database of its type: also one that the module which reads the files panics on.
func TestGeoIPOpen(t *testing.T) {
	city, asn := testGeoIPCity(), testGeoIPASN()

	// {C} and {A} stand for the paths of the City and of the ASN file.
	tests := []struct {
		name      string
		city, asn []byte
		on        bool
		problems  []string // A problem that ends with "(runtime error: " is the start of the text: the rest is the error of the Go runtime.
	}{
		{"both files", city, asn, true, nil},
		{"no file", nil, nil, false, nil},
		{"City file missing", nil, asn, false, []string{"the file '{C}' is missing."}},
		{"ASN file missing", city, nil, false, []string{"the file '{A}' is missing."}},
		{"City file empty", []byte{}, asn, false, []string{"'{C}': buffer is empty"}},
		{"ASN file empty", city, []byte{}, false, []string{"'{A}': buffer is empty"}},
		{"City file of 5 bytes", []byte("hello"), asn, false, []string{"'{C}': the file is no valid database (runtime error: "}},
		{"ASN file of 13 bytes", city, []byte("hello world!!"), false, []string{"'{A}': the file is no valid database (runtime error: "}},
		{"City file is a web page", []byte("<html><head><title>401 Unauthorized</title></head></html>\n"), asn, false, []string{"'{C}': invalid metadata type: 3"}},
		{"City file without its last 100 bytes", city[:len(city)-100], asn, false, []string{"'{C}': the file is no valid database (runtime error: "}},
		{"ASN file as City file", asn, asn, false, []string{"'{C}': wrong MaxMind DB City type: GeoLite2-ASN"}},
		{"City file as ASN file", city, city, false, []string{"'{A}': wrong MaxMind DB ASN type: GeoLite2-City"}},
		{"files swapped", asn, city, false, []string{"'{C}': wrong MaxMind DB City type: GeoLite2-ASN", "'{A}': wrong MaxMind DB ASN type: GeoLite2-City"}},
		{"City file missing, ASN file of 5 bytes", nil, []byte("hello"), false, []string{"the file '{C}' is missing.", "'{A}': the file is no valid database (runtime error: "}},
	}

	for _, test := range tests {
		files, problems, fileCity, fileASN, _ := testGeoIPOpen(t, test.city, test.asn)

		if (files != nil) != test.on {
			t.Errorf("%s: GeoIP on %t, expected %t", test.name, files != nil, test.on)
		}
		if len(problems) != len(test.problems) {
			t.Errorf("%s: problems %q, expected %d", test.name, problems, len(test.problems))
			continue
		}
		for n, problem := range problems {
			expected := strings.NewReplacer("{C}", fileCity, "{A}", fileASN).Replace(test.problems[n])
			if problem != expected && !(strings.HasSuffix(expected, "(runtime error: ") && strings.HasPrefix(problem, expected)) {
				t.Errorf("%s: problem %q, expected %q", test.name, problem, expected)
			}
		}
	}

	// A folder in the place of a file: the problem has the path once, and the error of the operating system.
	folder := t.TempDir()
	fileASN := filepath.Join(folder, "ASN.mmdb")
	if err := os.WriteFile(fileASN, asn, 0666); err != nil {
		t.Fatal(err)
	}

	files, problems := geoIPOpen(folder, fileASN, nil)
	if files != nil || len(problems) != 1 || !strings.HasPrefix(problems[0], "'"+folder+"': ") || strings.Count(problems[0], folder) != 1 || len(problems[0]) <= len(folder)+4 {
		t.Errorf("folder as City file: GeoIP on %t, problems %q", files != nil, problems)
	}
}

// TestGeoIPLookup tests the lookup of an IP address in the GeoIP files: the country, its largest subdivision, the city, and the autonomous system with its organization.
// An address without a record in a file has none of its values, and a record has the values that it holds.
func TestGeoIPLookup(t *testing.T) {
	files, problems, _, _, logged := testGeoIPOpen(t, testGeoIPCity(), testGeoIPASN())
	if files == nil {
		t.Fatalf("GeoIP is off: %q", problems)
	}

	tests := []struct {
		ip       string
		expected geoRecord
	}{
		{"192.0.2.1", geoRecord{country: "NL", subdivision: "North Holland", city: "Amsterdam", asNumber: 64496, organization: "Example Network B.V."}},
		{"192.0.2.255", geoRecord{country: "NL", subdivision: "North Holland", city: "Amsterdam", asNumber: 64496, organization: "Example Network B.V."}},
		{"::ffff:192.0.2.1", geoRecord{country: "NL", subdivision: "North Holland", city: "Amsterdam", asNumber: 64496, organization: "Example Network B.V."}},
		{"192.0.3.0", geoRecord{}},
		{"198.51.100.5", geoRecord{country: "DE"}}, // A record without a city, and no record in the ASN file.
		{"198.51.100.200", geoRecord{}},            // The network is the lower half.
		{"203.0.113.9", geoRecord{asNumber: 64511, organization: "Example Telecommunications Holding B.V."}},                                       // A record with the country that the network is registered in only.
		{"2001:db8::1", geoRecord{country: "CH", subdivision: "Zurich", city: "Zürich", asNumber: 4200000000, organization: "Example Carrier AG"}}, // A record with two subdivisions.
		{"2001:db9::1", geoRecord{}},
		{"10.1.2.3", geoRecord{}},
		{"127.0.0.1", geoRecord{}},
		{"fe80::1", geoRecord{}},
	}

	for _, test := range tests {
		if record := files.lookup(net.ParseIP(test.ip)); record != test.expected {
			t.Errorf("%s: %+v, expected %+v", test.ip, record, test.expected)
		}
	}

	// An IPv4 address in its form of 4 bytes, no address, and GeoIP off.
	if record := files.lookup(net.ParseIP("192.0.2.1").To4()); record.city != "Amsterdam" || record.asNumber != 64496 {
		t.Errorf("IPv4 address of 4 bytes: %+v", record)
	}
	if record := files.lookup(nil); record != (geoRecord{}) {
		t.Errorf("no address: %+v", record)
	}
	var off *geoIPFiles
	if record := off.lookup(net.ParseIP("192.0.2.1")); record != (geoRecord{}) {
		t.Errorf("GeoIP off: %+v", record)
	}

	if len(*logged) != 0 {
		t.Errorf("log: %q", *logged)
	}
}

// TestGeoIPLookupFails tests the lookup of an address whose record a file holds in a form that is not readable: it has none of the values of that file, and the values of the other one.
// The first lookup of each file that fails is written to the log. The record of the ASN file ends in the middle: the module which reads the files panics on it.
func TestGeoIPLookupFails(t *testing.T) {
	city := testMMDB("GeoLite2-City", map[string]any{
		"192.0.2.0/24":    map[string]any{"country": map[string]any{"iso_code": "NL"}, "weather": "rain"},
		"198.51.100.0/24": map[string]any{"country": map[string]any{"iso_code": "DE"}},
	})
	asn := testMMDB("GeoLite2-ASN", map[string]any{
		"198.51.100.0/24": map[string]any{"autonomous_system_number": uint32(64496)},
		"203.0.113.0/24":  testMMDBRaw{7<<5 | 2},
	})

	files, problems, fileCity, fileASN, logged := testGeoIPOpen(t, city, asn)
	if files == nil {
		t.Fatalf("GeoIP is off: %q", problems)
	}

	for range 3 {
		if record := files.lookup(net.ParseIP("192.0.2.1")); record != (geoRecord{}) {
			t.Errorf("record of the City file that is not readable: %+v", record)
		}
		if record := files.lookup(net.ParseIP("203.0.113.1")); record != (geoRecord{}) {
			t.Errorf("record of the ASN file that is not readable: %+v", record)
		}
		if record := files.lookup(net.ParseIP("198.51.100.1")); record != (geoRecord{country: "DE", asNumber: 64496}) {
			t.Errorf("record that is readable: %+v", record)
		}
	}

	if len(*logged) != 2 || (*logged)[0] != "[geoIPFiles.lookup] lookup in the file '"+fileCity+"': unknown City response key: weather, type: 7\n" ||
		!strings.HasPrefix((*logged)[1], "[geoIPFiles.lookup] lookup in the file '"+fileASN+"': the file is no valid database (runtime error: ") {
		t.Errorf("log: %q", *logged)
	}
}

// TestTextGeoIPOff tests the lines at the start of a client whose GeoIP is off for a problem with its files.
func TestTextGeoIPOff(t *testing.T) {
	c, _ := testConsole()

	if text := c.textGeoIPOff(nil); text != "" {
		t.Errorf("no problem: %q", text)
	}
	if text := c.textGeoIPOff([]string{"the file 'data/geoip/GeoLite2-ASN.mmdb' is missing."}); text != "GeoIP is off: the file 'data/geoip/GeoLite2-ASN.mmdb' is missing.\n" {
		t.Errorf("one problem: %q", text)
	}

	c, _ = testConsoleStyle(consoleStyle{colour: true, glyphs: true})

	if text := c.textGeoIPOff([]string{"the file 'a' is missing.", "'b': buffer is empty"}); text != "\x1b[31mGeoIP is off\x1b[0m: the file 'a' is missing.\n\x1b[31mGeoIP is off\x1b[0m: 'b': buffer is empty\n" {
		t.Errorf("two problems with colour: %q", text)
	}
}
