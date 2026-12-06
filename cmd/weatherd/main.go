package main

import (
	"context"
	"crypto/tls"
	"net"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	flagCert   = flag.String("cert", "/data/adb/modules/htcweather/certs/server.pem", "server certificate")
	flagKey    = flag.String("key", "/data/adb/modules/htcweather/certs/server-key.pem", "server key")
	flagListen = flag.String("listen", ":443", "TLS listen address")
	flagHTTP   = flag.String("http", "", "optional plain HTTP listen address (debug)")
	flagData   = flag.String("data", "/data/local/tmp/htcweather", "data/log directory")
	flagLog    = flag.String("log", "", "log file path (default <data>/weatherd.log)")
)

type cacheItem struct {
	at  time.Time
	pts []metPoint
	loc Loc
}

var (
	cacheMu sync.Mutex
	cache   = map[string]cacheItem{}
)

var logger *log.Logger

func logf(format string, args ...any) {
	if logger != nil {
		logger.Printf(format, args...)
	}
}

func getForecast(ctx context.Context, loc Loc) ([]metPoint, error) {
	k := "fc:" + fmt.Sprintf("%.4f,%.4f", loc.Lat, loc.Lon)
	cacheMu.Lock()
	if it, ok := cache[k]; ok && len(it.pts) > 0 && time.Since(it.at) < 10*time.Minute {
		cacheMu.Unlock()
		return it.pts, nil
	}
	cacheMu.Unlock()
	pts, err := metForecast(ctx, loc.Lat, loc.Lon)
	if err != nil {
		return nil, err
	}
	cacheMu.Lock()
	cache[k] = cacheItem{at: time.Now(), pts: pts, loc: loc}
	cacheMu.Unlock()
	return pts, nil
}

func getLoc(ctx context.Context, key string) (Loc, bool) {
	lat, lon, ok := decKey(key)
	if !ok {
		return Loc{}, false
	}
	k := "loc:" + fmt.Sprintf("%.4f,%.4f", lat, lon)
	cacheMu.Lock()
	if it, ok := cache[k]; ok && time.Since(it.at) < 30*time.Minute {
		cacheMu.Unlock()
		return it.loc, true
	}
	cacheMu.Unlock()
	loc := reverseGeocode(ctx, lat, lon)
	cacheMu.Lock()
	cache[k] = cacheItem{at: time.Now(), loc: loc}
	cacheMu.Unlock()
	return loc, true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeXML(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(v)
}

func parseQ(q string) (float64, float64, bool) {
	parts := strings.Split(q, ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	lat, e1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lon, e2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if e1 != nil || e2 != nil {
		return 0, 0, false
	}
	return lat, lon, true
}

type cityXML struct {
	XMLName xml.Name    `xml:"citylist"`
	Cities  []cityEntryXML `xml:"city"`
}
type cityEntryXML struct {
	ID      string  `xml:"cityid"`
	Name    string  `xml:"cityname"`
	Country string  `xml:"country"`
	Admin   string  `xml:"adminarea"`
	Lat     float64 `xml:"latitude"`
	Lon     float64 `xml:"longitude"`
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(c int) {
	s.code = c
	s.ResponseWriter.WriteHeader(c)
}

func handler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	sw := &statusWriter{ResponseWriter: w, code: 200}
	defer func() {
		if rec := recover(); rec != nil {
			logf("PANIC %s: %v", r.URL.Path, rec)
			defer func() { _ = recover() }()
			writeJSON(sw, 500, map[string]any{"Code": "Internal", "Message": fmt.Sprint(rec)})
		}
	}()
	defer func() {
		logf("%s %s?%s -> %d (%s)", r.Method, r.URL.Path, r.URL.RawQuery, sw.code, time.Since(start).Round(time.Millisecond))
	}()

	p := r.URL.Path
	q := r.URL.Query()
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	switch {
	case p == "/healthz":
		writeJSON(sw, 200, map[string]any{"ok": true, "time": time.Now().Format(time.RFC3339)})

	case strings.HasPrefix(p, "/locations/v1/cities/geoposition/search"):
		lat, lon, ok := parseQ(q.Get("q"))
		if !ok {
			writeJSON(sw, 400, map[string]any{"Code": "BadRequest", "Message": "q must be lat,lon"})
			return
		}
		loc := reverseGeocode(ctx, lat, lon)
		writeJSON(sw, 200, locObj(loc))

	case strings.HasPrefix(p, "/locations/v1/cities/autocomplete"):
		locs := geoSearch(ctx, q.Get("q"))
		arr := make([]any, 0, len(locs))
		for _, l := range locs {
			arr = append(arr, locObj(l))
		}
		writeJSON(sw, 200, arr)

	case strings.HasPrefix(p, "/locations/v1/search"):
		locs := geoSearch(ctx, q.Get("q"))
		arr := make([]any, 0, len(locs))
		for _, l := range locs {
			arr = append(arr, locObj(l))
		}
		writeJSON(sw, 200, arr)

	case strings.HasPrefix(p, "/currentconditions/v1/"):
		key := strings.TrimPrefix(p, "/currentconditions/v1/")
		key = strings.Split(key, "/")[0]
		loc, ok := getLoc(ctx, key)
		if !ok {
			writeJSON(sw, 404, map[string]any{"Code": "NotFound"})
			return
		}
		pts, err := getForecast(ctx, loc)
		if err != nil {
			logf("upstream current error: %v", err)
			writeJSON(sw, 502, map[string]any{"Code": "Upstream", "Message": err.Error()})
			return
		}
		writeJSON(sw, 200, []any{currentObj(loc, pts[0])})

	case strings.HasPrefix(p, "/forecasts/v1/daily/10day/"):
		key := strings.TrimPrefix(p, "/forecasts/v1/daily/10day/")
		key = strings.Split(key, "/")[0]
		loc, ok := getLoc(ctx, key)
		if !ok {
			writeJSON(sw, 404, map[string]any{"Code": "NotFound"})
			return
		}
		pts, err := getForecast(ctx, loc)
		if err != nil {
			logf("upstream daily error: %v", err)
			writeJSON(sw, 502, map[string]any{"Code": "Upstream", "Message": err.Error()})
			return
		}
		writeJSON(sw, 200, dailyObj(loc, pts))

	case strings.HasPrefix(p, "/forecasts/v1/hourly/12hour/"):
		key := strings.TrimPrefix(p, "/forecasts/v1/hourly/12hour/")
		key = strings.Split(key, "/")[0]
		loc, ok := getLoc(ctx, key)
		if !ok {
			writeJSON(sw, 404, map[string]any{"Code": "NotFound"})
			return
		}
		pts, err := getForecast(ctx, loc)
		if err != nil {
			logf("upstream hourly error: %v", err)
			writeJSON(sw, 502, map[string]any{"Code": "Upstream", "Message": err.Error()})
			return
		}
		writeJSON(sw, 200, hourlyList(loc, pts, 12))

	case strings.HasPrefix(p, "/widget/htc2/city-find"):
		locs := geoSearch(ctx, q.Get("q"))
		if len(locs) == 0 {
			locs = geoSearch(ctx, q.Get("location"))
		}
		out := cityXML{}
		for _, l := range locs {
			out.Cities = append(out.Cities, cityEntryXML{
				ID: l.Key, Name: l.Name, Country: l.Country, Admin: l.Admin, Lat: l.Lat, Lon: l.Lon,
			})
		}
		writeXML(sw, 200, out)

	case strings.HasPrefix(p, "/locations/v1/"):
		key := strings.TrimPrefix(p, "/locations/v1/")
		key = strings.Split(key, "/")[0]
		loc, ok := getLoc(ctx, key)
		if !ok {
			writeJSON(sw, 404, map[string]any{"Code": "NotFound"})
			return
		}
		writeJSON(sw, 200, locObj(loc))

	default:
		logf("unhandled path: %s", p)
		writeJSON(sw, 404, map[string]any{"Code": "NotFound", "Path": p})
	}
}

func initResolver() {
	servers := []string{"223.5.5.5:53", "119.29.29.29:53", "180.76.76.76:53", "1.1.1.1:53"}
	net.DefaultResolver = &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			var lastErr error
			for _, s := range servers {
				d := net.Dialer{Timeout: 4 * time.Second}
				c, err := d.DialContext(ctx, "udp", s)
				if err == nil {
					return c, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
}

func main() {
	flag.Parse()
	initResolver()
	if *flagLog == "" {
		*flagLog = filepath.Join(*flagData, "weatherd.log")
	}
	_ = os.MkdirAll(*flagData, 0o755)
	f, err := os.OpenFile(*flagLog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		log.Printf("open log: %v", err)
	} else {
		logger = log.New(f, "", log.LstdFlags)
	}
	logf("starting weatherd listen=%s http=%s", *flagListen, *flagHTTP)

	if *flagHTTP != "" {
		go func() {
			srv := &http.Server{Addr: *flagHTTP, Handler: http.HandlerFunc(handler)}
			logf("http debug listener: %v", srv.ListenAndServe())
		}()
	}

	srv := &http.Server{
		Addr:      *flagListen,
		Handler:   http.HandlerFunc(handler),
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}},
	}
	logf("tls listener: %v", srv.ListenAndServeTLS(*flagCert, *flagKey))
}
