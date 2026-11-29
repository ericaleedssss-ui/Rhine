package app

import (
	_ "embed"
	"slices"
	"strings"
	"sync"
)

// NMC station names and IDs from /rest/province and /rest/province/{code}, 2026-11-28.
// For 淮安, use the station linked from NMC's public forecast page.
// The live directory covers places added after this snapshot.
//
//go:embed sidebar_weather_stations.tsv
var nmcStationSnapshot string

var nmcDirectory = sync.OnceValue(func() map[string][]sideWeatherPlace {
	index := make(map[string][]sideWeatherPlace)
	for line := range strings.SplitSeq(strings.TrimSpace(nmcStationSnapshot), "\n") {
		region, rest, _ := strings.Cut(line, "\t")
		city, station, ok := strings.Cut(rest, "\t")
		if ok {
			city = strings.TrimSpace(city)
			name := weatherName(city)
			place := sideWeatherPlace{City: city, Region: weatherName(region), Country: "CN", Station: strings.TrimSpace(station)}
			index[name] = append(index[name], place)
		}
	}
	return index
})

func nmcStationPlace(city, region string, stations []sideWeatherPlace) (place sideWeatherPlace, ambiguous bool) {
	name := weatherName(city)
	best := 0
	for _, station := range stations {
		if region != "" && station.Region != region {
			continue
		}
		score := 0
		// Prefer the exact station name, then compare a name without its administrative suffix.
		switch stationName := weatherName(station.City); {
		case city == station.City:
			score = 2
		case name == stationName && (city == name || station.City == stationName):
			score = 1
		}
		if score > best {
			place, best, ambiguous = station, score, false
		} else if score > 0 && score == best {
			ambiguous = true
		}
	}
	if ambiguous {
		return sideWeatherPlace{}, true
	}
	return place, false
}

func nmcDirectoryPlace(city, region string) (sideWeatherPlace, bool) {
	if city == "" {
		return sideWeatherPlace{}, false
	}
	return nmcStationPlace(city, region, nmcDirectory()[weatherName(city)])
}

func nmcCityQuery(query string) (city, region string) {
	city, qualifier, qualified := strings.Cut(strings.ReplaceAll(query, "，", ","), ",")
	if qualified {
		region = weatherName(qualifier)
		if !slices.Contains(weatherRegions, region) {
			return "", ""
		}
	}
	return strings.TrimSpace(city), region
}
