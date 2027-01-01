/*
File Name:  GeoIP.go
Copyright:  2027 Kleissner Ventures Ltd
Author:     Peter Kleissner

GeoIP information of an IP address: its country, the subdivision of the country, its city, and the autonomous system (AS) with the organization that it belongs to.
It is read from the GeoLite2 City and GeoLite2 ASN databases of MaxMind, which the user downloads from https://dev.maxmind.com/geoip/geolite2-free-geolocation-data/.
*/

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"sync"

	"github.com/IncSW/geoip2"
)

// geoIPCityDefault and geoIPASNDefault are the GeoIP files of a config file that names none. They are relative to the folder that the client runs in.
const geoIPCityDefault = "data/geoip/GeoLite2-City.mmdb"
const geoIPASNDefault = "data/geoip/GeoLite2-ASN.mmdb"

// geoIP are the GeoIP files of the client. They are opened once, at its start. It is nil if GeoIP is off.
var geoIP *geoIPFiles

// geoIPFiles are the two GeoIP files, which are held in memory.
type geoIPFiles struct {
	city *geoip2.CityReader
	asn  *geoip2.ASNReader

	// log writes a message to the log. The first lookup of each file that fails is written to it.
	log               func(function, format string, v ...interface{})
	cityLog, asnLog   sync.Once
	fileCity, fileASN string
}

// geoRecord is what the GeoIP files hold for an IP address. A value that they lack is empty or 0.
type geoRecord struct {
	country      string // Country as its 2-letter code.
	subdivision  string // Name of the largest subdivision of the country in English, like a state or a region.
	city         string // Name of the city in English.
	asNumber     uint32 // Number of the autonomous system.
	organization string // Organization that the autonomous system belongs to: the name of the network operator.
}

// geoIPCall calls a function of the module that reads the files, and returns a panic of it as an error. The module panics on some files that are no database.
func geoIPCall(call func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the file is no valid database (%v)", r)
		}
	}()

	return call()
}

// geoIPOpen opens the two GeoIP files. GeoIP is on if both are there and each one is a database of its type: the files are returned then.
// It is off without a problem if none of the files is there. Otherwise each file that is missing and each one that is not readable is a problem: a text with the file and the error.
func geoIPOpen(fileCity, fileASN string, log func(function, format string, v ...interface{})) (files *geoIPFiles, problems []string) {
	_, errCity := os.Stat(fileCity)
	_, errASN := os.Stat(fileASN)

	if errors.Is(errCity, os.ErrNotExist) && errors.Is(errASN, os.ErrNotExist) {
		return nil, nil
	}

	files = &geoIPFiles{log: log, fileCity: fileCity, fileASN: fileASN}

	// open opens one of the files, and returns the problem with it.
	open := func(file string, errStat error, read func() error) {
		if errors.Is(errStat, os.ErrNotExist) {
			problems = append(problems, fmt.Sprintf("the file '%s' is missing.", file))
		} else if err := geoIPCall(read); err != nil {
			// The error of the operating system is printed without the path, which it repeats.
			var pathError *fs.PathError
			if errors.As(err, &pathError) {
				err = pathError.Err
			}
			problems = append(problems, fmt.Sprintf("'%s': %s", file, err.Error()))
		}
	}

	open(fileCity, errCity, func() (err error) {
		files.city, err = geoip2.NewCityReaderFromFile(fileCity)
		return err
	})
	open(fileASN, errASN, func() (err error) {
		files.asn, err = geoip2.NewASNReaderFromFile(fileASN)
		return err
	})

	if len(problems) > 0 {
		return nil, problems
	}

	return files, nil
}

// textGeoIPOff returns the lines that the client prints at its start if GeoIP is off for a problem with its files: one line for each problem.
func (c *console) textGeoIPOff(problems []string) (text string) {
	for _, problem := range problems {
		text += fmt.Sprintf("%s: %s\n", c.colour(colourRed, "GeoIP is off"), problem)
	}

	return text
}

// lookup returns what the GeoIP files hold for the IP address. An address without a record in a file, like a private one, has none of the values of that file.
// A lookup that fails has no values either. The first one of each file is written to the log.
func (files *geoIPFiles) lookup(ip net.IP) (record geoRecord) {
	if files == nil || ip == nil {
		return record
	}

	var city *geoip2.CityResult
	if err := geoIPCall(func() (err error) {
		city, err = files.city.Lookup(ip)
		return err
	}); err == nil {
		record.country = city.Country.ISOCode
		if len(city.Subdivisions) > 0 {
			record.subdivision = city.Subdivisions[0].Names["en"]
		}
		record.city = city.City.Names["en"]
	} else if !errors.Is(err, geoip2.ErrNotFound) {
		files.cityLog.Do(func() { files.log("geoIPFiles.lookup", "lookup in the file '%s': %s\n", files.fileCity, err.Error()) })
	}

	var asn *geoip2.ASN
	if err := geoIPCall(func() (err error) {
		asn, err = files.asn.Lookup(ip)
		return err
	}); err == nil {
		record.asNumber = asn.AutonomousSystemNumber
		record.organization = asn.AutonomousSystemOrganization
	} else if !errors.Is(err, geoip2.ErrNotFound) {
		files.asnLog.Do(func() { files.log("geoIPFiles.lookup", "lookup in the file '%s': %s\n", files.fileASN, err.Error()) })
	}

	return record
}
