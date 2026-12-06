package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Android has no /etc/ssl/certs bundle; Go's default root lookup finds nothing.
// Build a pool from the platform CA store instead.
func systemRoots() *x509.CertPool {
	pool := x509.NewCertPool()
	found := false
	dirs := []string{
		"/system/etc/security/cacerts",
		"/apex/com.android.conscrypt/cacerts",
		"/etc/security/cacerts",
	}
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			if block, _ := pem.Decode(b); block != nil && block.Type == "CERTIFICATE" {
				if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
					pool.AddCert(cert)
					found = true
				}
			}
		}
	}
	if !found {
		return nil
	}
	return pool
}

var httpClient = &http.Client{
	Timeout: 12 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: systemRoots()},
	},
}

const userAgent = "htcweather-local/1.0 (personal HTC weather bridge; contact: local)"

type Loc struct {
	Key         string
	Name        string
	EnglishName string
	CountryID   string
	Country     string
	AdminID     string
	Admin       string
	Lat         float64
	Lon         float64
	TZ          string
	TZOffset    float64 // hours
}

func getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ---------- timezone ----------

func tzFor(countryCode string, lat, lon float64) (string, float64) {
	switch strings.ToUpper(countryCode) {
	case "HK":
		return "Asia/Hong_Kong", 8
	case "CN":
		return "Asia/Shanghai", 8
	case "TW":
		return "Asia/Taipei", 8
	case "MO":
		return "Asia/Macau", 8
	case "JP":
		return "Asia/Tokyo", 9
	case "KR":
		return "Asia/Seoul", 9
	case "SG":
		return "Asia/Singapore", 8
	case "TH":
		return "Asia/Bangkok", 7
	case "MY":
		return "Asia/Kuala_Lumpur", 8
	case "PH":
		return "Asia/Manila", 8
	case "VN":
		return "Asia/Ho_Chi_Minh", 7
	case "GB":
		return "Europe/London", 0
	case "US":
		return "America/New_York", -5
	}
	off := math.Round(lon / 15.0)
	return "UTC", off
}

func localTime(l Loc, t time.Time) time.Time {
	return t.In(time.FixedZone(l.TZ, int(l.TZOffset*3600)))
}

// ---------- reverse geocoding ----------

type bdcResp struct {
	City                 string `json:"city"`
	Locality             string `json:"locality"`
	CountryName          string `json:"countryName"`
	CountryCode          string `json:"countryCode"`
	PrincipalSubdivision string `json:"principalSubdivision"`
}

func reverseGeocode(ctx context.Context, lat, lon float64) Loc {
	u := fmt.Sprintf("https://api.bigdatacloud.net/data/reverse-geocode-client?latitude=%.5f&longitude=%.5f&localityLanguage=zh", lat, lon)
	var r bdcResp
	if err := getJSON(ctx, u, &r); err == nil {
		name := r.City
		if name == "" {
			name = r.Locality
		}
		if name == "" {
			name = r.CountryName
		}
		if name != "" {
			tz, off := tzFor(r.CountryCode, lat, lon)
			return Loc{
				Key: encKey(lat, lon), Name: name, EnglishName: name,
				CountryID: r.CountryCode, Country: r.CountryName,
				Admin: r.PrincipalSubdivision, AdminID: r.PrincipalSubdivision,
				Lat: lat, Lon: lon, TZ: tz, TZOffset: off,
			}
		}
	}
	return nearestCity(lat, lon)
}

type cityEntry struct {
	Name string
	Lat  float64
	Lon  float64
	C    string
	TZ   string
	Off  float64
}

var fallbackCities = []cityEntry{
	{"香港", 22.3193, 114.1694, "HK", "Asia/Hong_Kong", 8},
	{"九龙", 22.3167, 114.1833, "HK", "Asia/Hong_Kong", 8},
	{"深圳", 22.5431, 114.0579, "CN", "Asia/Shanghai", 8},
	{"广州", 23.1291, 113.2644, "CN", "Asia/Shanghai", 8},
	{"澳门", 22.1987, 113.5439, "MO", "Asia/Macau", 8},
	{"台北", 25.0330, 121.5654, "TW", "Asia/Taipei", 8},
	{"上海", 31.2304, 121.4737, "CN", "Asia/Shanghai", 8},
	{"北京", 39.9042, 116.4074, "CN", "Asia/Shanghai", 8},
	{"东京", 35.6762, 139.6503, "JP", "Asia/Tokyo", 9},
	{"曼谷", 13.7563, 100.5018, "TH", "Asia/Bangkok", 7},
	{"新加坡", 1.3521, 103.8198, "SG", "Asia/Singapore", 8},
}

func nearestCity(lat, lon float64) Loc {
	best := fallbackCities[0]
	bestD := math.MaxFloat64
	for _, c := range fallbackCities {
		d := (c.Lat-lat)*(c.Lat-lat) + (c.Lon-lon)*(c.Lon-lon)
		if d < bestD {
			bestD = d
			best = c
		}
	}
	return Loc{
		Key: encKey(lat, lon), Name: best.Name, EnglishName: best.Name,
		CountryID: best.C, Country: best.C, Lat: lat, Lon: lon,
		TZ: best.TZ, TZOffset: best.Off,
	}
}

// ---------- city search ----------

type omGeoResp struct {
	Results []struct {
		ID          int     `json:"id"`
		Name        string  `json:"name"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
		Country     string  `json:"country"`
		CountryCode string  `json:"country_code"`
		Admin1      string  `json:"admin1"`
		Timezone    string  `json:"timezone"`
	} `json:"results"`
}

func geoSearch(ctx context.Context, q string) []Loc {
	u := "https://geocoding-api.open-meteo.com/v1/search?name=" + url.QueryEscape(q) + "&count=10&language=zh&format=json"
	var r omGeoResp
	if err := getJSON(ctx, u, &r); err != nil {
		return nil
	}
	out := make([]Loc, 0, len(r.Results))
	for _, x := range r.Results {
		tz := x.Timezone
		off := 8.0
		if tz != "" {
			if z, err := time.LoadLocation(tz); err == nil {
				_, o := time.Now().In(z).Zone()
				off = float64(o) / 3600
			}
		}
		out = append(out, Loc{
			Key: encKey(x.Latitude, x.Longitude), Name: x.Name, EnglishName: x.Name,
			CountryID: x.CountryCode, Country: x.Country, Admin: x.Admin1, AdminID: x.Admin1,
			Lat: x.Latitude, Lon: x.Longitude, TZ: tz, TZOffset: off,
		})
	}
	return out
}

// ---------- MET Norway ----------

type metPoint struct {
	Time time.Time `json:"time"`
	Data struct {
		Instant struct {
			Details map[string]float64 `json:"details"`
		} `json:"instant"`
		Next1 *struct {
			Summary struct {
				SymbolCode string `json:"symbol_code"`
			} `json:"summary"`
			Details struct {
				PrecipitationAmount float64 `json:"precipitation_amount"`
			} `json:"details"`
		} `json:"next_1_hours"`
		Next6 *struct {
			Summary struct {
				SymbolCode string `json:"symbol_code"`
			} `json:"summary"`
		} `json:"next_6_hours"`
	} `json:"data"`
}

type metResp struct {
	Properties struct {
		Timeseries []metPoint `json:"timeseries"`
	} `json:"properties"`
}

func metForecast(ctx context.Context, lat, lon float64) ([]metPoint, error) {
	u := fmt.Sprintf("https://api.met.no/weatherapi/locationforecast/2.0/compact?lat=%.4f&lon=%.4f", lat, lon)
	var r metResp
	if err := getJSON(ctx, u, &r); err != nil {
		return nil, err
	}
	if len(r.Properties.Timeseries) == 0 {
		return nil, fmt.Errorf("empty timeseries")
	}
	return r.Properties.Timeseries, nil
}
