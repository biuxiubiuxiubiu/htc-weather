package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// AccuWeather-compatible location keys are opaque numeric strings for the app.
// Encode lat/lon into 7+7 digits so the key is stateless and reversible.
func encKey(lat, lon float64) string {
	a := int(math.Round((lat + 90) * 10000))
	b := int(math.Round((lon + 180) * 10000))
	return fmt.Sprintf("%07d%07d", a, b)
}

func decKey(k string) (float64, float64, bool) {
	if len(k) != 14 {
		return 0, 0, false
	}
	a, err1 := strconv.Atoi(k[:7])
	b, err2 := strconv.Atoi(k[7:])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return float64(a)/10000 - 90, float64(b)/10000 - 180, true
}

func tempObj(c float64) map[string]any {
	return map[string]any{
		"Metric":   map[string]any{"Value": round1(c), "Unit": "C", "UnitType": 17},
		"Imperial": map[string]any{"Value": round1(c*9/5 + 32), "Unit": "F", "UnitType": 18},
	}
}

func distObj(km float64) map[string]any {
	return map[string]any{
		"Metric":   map[string]any{"Value": round1(km), "Unit": "km", "UnitType": 6},
		"Imperial": map[string]any{"Value": round1(km * 0.621371), "Unit": "mi", "UnitType": 5},
	}
}

func speedObj(kmh float64) map[string]any {
	return map[string]any{
		"Metric":   map[string]any{"Value": round1(kmh), "Unit": "km/h", "UnitType": 7},
		"Imperial": map[string]any{"Value": round1(kmh * 0.621371), "Unit": "mph", "UnitType": 9},
	}
}

func flatVal(v float64, unit string, ut int) map[string]any {
	return map[string]any{"Value": round1(v), "Unit": unit, "UnitType": ut}
}

func precipObj(mm float64) map[string]any {
	return map[string]any{
		"Metric":   map[string]any{"Value": round1(mm), "Unit": "mm", "UnitType": 3},
		"Imperial": map[string]any{"Value": round1(mm / 25.4), "Unit": "in", "UnitType": 1},
	}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func dirName(deg float64) (string, string) {
	zh := []string{"北", "东北", "东", "东南", "南", "西南", "西", "西北"}
	en := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	i := int((deg+22.5)/45) % 8
	if i < 0 {
		i += 8
	}
	return zh[i], en[i]
}

func dewPoint(t, rh float64) float64 {
	if rh <= 0 {
		rh = 50
	}
	a, b := 17.625, 243.04
	g := math.Log(rh/100) + (a*t)/(b+t)
	return (b * g) / (a - g)
}

func humidityAt(d map[string]float64) float64 {
	if v, ok := d["relative_humidity"]; ok {
		return v
	}
	return 60
}

// iconFor maps MET Norway symbol_code to AccuWeather icon numbers and Chinese text.
func iconFor(sym string, isDay bool) (int, string) {
	s := strings.ToLower(sym)
	night := strings.Contains(s, "_night")
	s = strings.ReplaceAll(s, "_day", "")
	s = strings.ReplaceAll(s, "_night", "")
	switch {
	case strings.HasPrefix(s, "clearsky"):
		if night || !isDay {
			return 33, "晴"
		}
		return 1, "晴"
	case strings.HasPrefix(s, "fair"):
		if night || !isDay {
			return 34, "晴间多云"
		}
		return 2, "晴间多云"
	case strings.HasPrefix(s, "partlycloudy"):
		if night || !isDay {
			return 35, "多云"
		}
		return 3, "局部多云"
	case strings.HasPrefix(s, "cloudy"):
		return 7, "多云"
	case strings.HasPrefix(s, "fog"):
		return 11, "雾"
	case strings.Contains(s, "thunder"):
		return 15, "雷阵雨"
	case strings.HasPrefix(s, "heavyrain"):
		return 18, "大雨"
	case strings.HasPrefix(s, "lightrain"):
		return 12, "小雨"
	case strings.HasPrefix(s, "rainshowers"):
		return 12, "阵雨"
	case strings.HasPrefix(s, "rain"):
		return 18, "雨"
	case strings.HasPrefix(s, "heavysnow"):
		return 22, "大雪"
	case strings.HasPrefix(s, "lightsnow"):
		return 19, "小雪"
	case strings.HasPrefix(s, "snowshowers"):
		return 19, "阵雪"
	case strings.HasPrefix(s, "snow"):
		return 22, "雪"
	case strings.HasPrefix(s, "sleet"):
		return 29, "雨夹雪"
	}
	return 3, "多云"
}

func locObj(l Loc) map[string]any {
	tzCode := l.TZ
	if i := strings.LastIndex(tzCode, "/"); i >= 0 {
		tzCode = tzCode[i+1:]
	}
	return map[string]any{
		"Version":           1,
		"Key":               l.Key,
		"Type":              "City",
		"Rank":              10,
		"LocalizedName":     l.Name,
		"EnglishName":       l.EnglishName,
		"PrimaryPostalCode": "",
		"Region": map[string]any{
			"ID": "ASI", "LocalizedName": "亚洲", "EnglishName": "Asia",
		},
		"Country": map[string]any{
			"ID": l.CountryID, "LocalizedName": l.Country, "EnglishName": l.Country,
		},
		"AdministrativeArea": map[string]any{
			"ID": l.AdminID, "LocalizedName": l.Admin, "EnglishName": l.Admin,
		},
		"TimeZone": map[string]any{
			"Code":             tzCode,
			"Name":             l.TZ,
			"GmtOffset":        l.TZOffset,
			"IsDaylightSaving": false,
			"NextOffsetChange": nil,
		},
		"GeoPosition": map[string]any{
			"Latitude":  l.Lat,
			"Longitude": l.Lon,
			"Elevation": map[string]any{
				"Metric":   map[string]any{"Value": 20, "Unit": "m", "UnitType": 7},
				"Imperial": map[string]any{"Value": 66, "Unit": "ft", "UnitType": 0},
			},
		},
		"IsAlias":               false,
		"SupplementalAdminAreas": []any{},
		"DataSets": []string{
			"AirQualityCurrentConditions", "AirQualityForecasts", "Alerts",
			"ForecastConfidence", "MinuteCast", "Radar",
		},
	}
}

func isoLocal(t time.Time, off float64) string {
	return t.In(time.FixedZone("L", int(off*3600))).Format("2006-01-02T15:04:05-07:00")
}

func isDaytime(t time.Time, off float64) bool {
	h := t.In(time.FixedZone("L", int(off*3600))).Hour()
	return h >= 6 && h < 18
}

func currentObj(l Loc, p metPoint) map[string]any {
	d := p.Data.Instant.Details
	t := d["air_temperature"]
	rh := humidityAt(d)
	windMs := d["wind_speed"]
	windKmh := windMs * 3.6
	deg := d["wind_from_direction"]
	cloud := d["cloud_area_fraction"]
	press := d["air_pressure_at_sea_level"]
	sym := ""
	precip := 0.0
	if p.Data.Next1 != nil {
		sym = p.Data.Next1.Summary.SymbolCode
		precip = p.Data.Next1.Details.PrecipitationAmount
	}
	day := isDaytime(p.Time, l.TZOffset)
	icon, text := iconFor(sym, day)
	zh, en := dirName(deg)
	uv := 5
	uvText := "中等"
	if !day {
		uv = 0
		uvText = "低"
	}
	return map[string]any{
		"LocalObservationDateTime": isoLocal(p.Time, l.TZOffset),
		"EpochTime":                p.Time.Unix(),
		"WeatherText":              text,
		"WeatherIcon":              icon,
		"HasPrecipitation":         precip > 0.05,
		"PrecipitationType":        nil,
		"IsDayTime":                day,
		"Temperature":              tempObj(t),
		"RealFeelTemperature":      tempObj(t),
		"RealFeelTemperatureShade": tempObj(t),
		"RelativeHumidity":         int(rh),
		"IndoorRelativeHumidity":   int(rh),
		"DewPoint":                 tempObj(dewPoint(t, rh)),
		"Wind": map[string]any{
			"Direction": map[string]any{"Degrees": deg, "Localized": zh, "English": en},
			"Speed":     speedObj(windKmh),
		},
		"WindGust": map[string]any{
			"Speed": speedObj(windKmh * 1.3),
		},
		"UVIndex":                  uv,
		"UVIndexText":              uvText,
		"Visibility":               distObj(16),
		"ObstructionsToVisibility": "",
		"CloudCover":               int(cloud),
		"Ceiling":                  distObj(3000),
		"Pressure": map[string]any{
			"Metric":   map[string]any{"Value": round1(press), "Unit": "mb", "UnitType": 14},
			"Imperial": map[string]any{"Value": round1(press * 0.02953), "Unit": "inHg", "UnitType": 12},
		},
		"PressureTendency": map[string]any{"LocalizedText": "稳定", "Code": "S"},
		"Past24HourTemperatureDeparture": tempObj(0),
		"ApparentTemperature":            tempObj(t),
		"WindChillTemperature":           tempObj(t),
		"WetBulbTemperature":             tempObj(t),
		"Precip1hr":                      precipObj(precip),
		"PrecipitationSummary": map[string]any{
			"Precipitation": precipObj(precip),
			"PastHour":      precipObj(precip),
			"Past3Hours":    precipObj(precip * 3),
			"Past6Hours":    precipObj(precip * 6),
			"Past9Hours":    precipObj(precip * 9),
			"Past12Hours":   precipObj(precip * 12),
			"Past18Hours":   precipObj(precip * 18),
			"Past24Hours":   precipObj(precip * 24),
		},
		"TemperatureSummary": map[string]any{
			"Past6HourRange":  map[string]any{"Minimum": tempObj(t - 2), "Maximum": tempObj(t + 2)},
			"Past12HourRange": map[string]any{"Minimum": tempObj(t - 3), "Maximum": tempObj(t + 3)},
			"Past24HourRange": map[string]any{"Minimum": tempObj(t - 4), "Maximum": tempObj(t + 4)},
		},
		"MobileLink": "http://www.accuweather.com/",
		"Link":       "http://www.accuweather.com/",
	}
}

func sunTimes(l Loc, day time.Time) (time.Time, time.Time) {
	n := float64(day.YearDay())
	decl := 23.44 * math.Sin(2*math.Pi*(284+n)/365) * math.Pi / 180
	lat := l.Lat * math.Pi / 180
	cosH := -math.Tan(lat) * math.Tan(decl)
	if cosH > 1 {
		cosH = 1
	}
	if cosH < -1 {
		cosH = -1
	}
	h := math.Acos(cosH) * 180 / math.Pi / 15
	solarNoon := 12 - l.Lon/15 + l.TZOffset
	baseT := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.FixedZone("L", int(l.TZOffset*3600)))
	rise := baseT.Add(time.Duration((solarNoon - h) * float64(time.Hour)))
	set := baseT.Add(time.Duration((solarNoon + h) * float64(time.Hour)))
	return rise, set
}

type dayAgg struct {
	date   string
	min    float64
	max    float64
	hasT   bool
	sym    string
	precip float64
	night  string
}

func dailyObj(l Loc, pts []metPoint) map[string]any {
	aggs := map[string]*dayAgg{}
	order := []string{}
	for _, p := range pts {
		lt := p.Time.In(time.FixedZone("L", int(l.TZOffset*3600)))
		key := lt.Format("2006-01-02")
		a := aggs[key]
		if a == nil {
			a = &dayAgg{date: key, min: 999, max: -999}
			aggs[key] = a
			order = append(order, key)
		}
		t := p.Data.Instant.Details["air_temperature"]
		if !a.hasT || t < a.min {
			a.min = t
		}
		if !a.hasT || t > a.max {
			a.max = t
		}
		a.hasT = true
		if p.Data.Next6 != nil {
			a.sym = p.Data.Next6.Summary.SymbolCode
		} else if p.Data.Next1 != nil {
			a.sym = p.Data.Next1.Summary.SymbolCode
		}
		if p.Data.Next1 != nil {
			a.precip += p.Data.Next1.Details.PrecipitationAmount
		}
	}

	forecasts := []any{}
	for i, key := range order {
		if i >= 10 {
			break
		}
		a := aggs[key]
		d, _ := time.ParseInLocation("2006-01-02", a.date, time.FixedZone("L", int(l.TZOffset*3600)))
		icon, text := iconFor(a.sym, true)
		nIcon, nText := iconFor(a.sym, false)
		rise, set := sunTimes(l, d)
		forecasts = append(forecasts, map[string]any{
			"Date":      isoLocal(d.Add(7*time.Hour), l.TZOffset),
			"EpochDate": d.Add(7 * time.Hour).Unix(),
			"Temperature": map[string]any{
				"Minimum": flatVal(a.min, "C", 17),
				"Maximum": flatVal(a.max, "C", 17),
			},
			"RealFeelTemperature": map[string]any{
				"Minimum": flatVal(a.min, "C", 17),
				"Maximum": flatVal(a.max, "C", 17),
			},
			"RealFeelTemperatureShade": map[string]any{
				"Minimum": flatVal(a.min, "C", 17),
				"Maximum": flatVal(a.max, "C", 17),
			},
			"Day": map[string]any{
				"Icon": icon, "IconPhrase": text, "HasPrecipitation": a.precip > 0.05,
				"PrecipitationType": nil, "PrecipitationIntensity": nil,
				"ShortPhrase": text, "LongPhrase": text,
				"PrecipitationProbability": 0, "ThunderstormProbability": 0,
				"RainProbability": 0, "SnowProbability": 0, "IceProbability": 0,
				"Wind": map[string]any{
					"Direction": map[string]any{"Degrees": 0, "Localized": "北", "English": "N"},
					"Speed":     flatVal(0, "km/h", 7),
				},
				"WindGust":              map[string]any{"Speed": flatVal(0, "km/h", 7)},
				"TotalLiquid":           flatVal(0, "mm", 3),
				"Rain":                  flatVal(0, "mm", 3),
				"Snow":                  flatVal(0, "cm", 4),
				"Ice":                   flatVal(0, "mm", 3),
				"HoursOfPrecipitation":  0,
				"HoursOfRain":           0,
				"HoursOfSnow":           0,
				"HoursOfIce":            0,
				"CloudCover":            0,
			},
			"Night": map[string]any{
				"Icon": nIcon, "IconPhrase": nText, "HasPrecipitation": a.precip > 0.05,
				"PrecipitationType": nil, "PrecipitationIntensity": nil,
				"ShortPhrase": nText, "LongPhrase": nText,
				"PrecipitationProbability": 0, "ThunderstormProbability": 0,
				"RainProbability": 0, "SnowProbability": 0, "IceProbability": 0,
				"Wind": map[string]any{
					"Direction": map[string]any{"Degrees": 0, "Localized": "北", "English": "N"},
					"Speed":     flatVal(0, "km/h", 7),
				},
				"WindGust":              map[string]any{"Speed": flatVal(0, "km/h", 7)},
				"TotalLiquid":           flatVal(0, "mm", 3),
				"Rain":                  flatVal(0, "mm", 3),
				"Snow":                  flatVal(0, "cm", 4),
				"Ice":                   flatVal(0, "mm", 3),
				"HoursOfPrecipitation":  0,
				"HoursOfRain":           0,
				"HoursOfSnow":           0,
				"HoursOfIce":            0,
				"CloudCover":            0,
			},
			"Sun": map[string]any{
				"Rise":      isoLocal(rise, l.TZOffset),
				"EpochRise": rise.Unix(),
				"Set":       isoLocal(set, l.TZOffset),
				"EpochSet":  set.Unix(),
			},
			"Moon": map[string]any{
				"Rise":      isoLocal(rise.Add(12*time.Hour), l.TZOffset),
				"EpochRise": rise.Add(12 * time.Hour).Unix(),
				"Set":       isoLocal(set.Add(12*time.Hour), l.TZOffset),
				"EpochSet":  set.Add(12 * time.Hour).Unix(),
				"Phase":     "WaxingCrescent",
				"Age":       5,
			},
			"HoursOfSun":      11.5,
			"DegreeDaySummary": map[string]any{
				"Heating": flatVal(0, "C", 17),
				"Cooling": flatVal(0, "C", 17),
			},
			"AirAndPollen": []any{
				map[string]any{"Name": "空气质量", "Value": 50, "Category": "良", "CategoryValue": 2, "Type": "AirQuality"},
				map[string]any{"Name": "过敏指数", "Value": 2, "Category": "低", "CategoryValue": 1, "Type": "Grass"},
				map[string]any{"Name": "紫外线", "Value": 5, "Category": "中等", "CategoryValue": 3, "Type": "UVIndex"},
			},
			"Sources":     []string{"AccuWeather"},
			"MobileLink":  "http://www.accuweather.com/",
			"Link":        "http://www.accuweather.com/",
		})
	}
	return map[string]any{
		"Headline": map[string]any{
			"EffectiveDate":     isoLocal(time.Now(), l.TZOffset),
			"EffectiveEpochDate": time.Now().Unix(),
			"Severity":          1,
			"Text":              "本地天气服务",
			"Category":          "general",
			"EndDate":           nil,
			"EndEpochDate":      nil,
			"MobileLink":        "http://www.accuweather.com/",
			"Link":              "http://www.accuweather.com/",
		},
		"DailyForecasts": forecasts,
	}
}

func hourlyList(l Loc, pts []metPoint, n int) []any {
	out := []any{}
	now := time.Now().Add(-30 * time.Minute)
	for _, p := range pts {
		if p.Time.Before(now) {
			continue
		}
		sym := ""
		if p.Data.Next1 != nil {
			sym = p.Data.Next1.Summary.SymbolCode
		}
		day := isDaytime(p.Time, l.TZOffset)
		icon, text := iconFor(sym, day)
		t := p.Data.Instant.Details["air_temperature"]
		out = append(out, map[string]any{
			"DateTime":        isoLocal(p.Time, l.TZOffset),
			"EpochDateTime":   p.Time.Unix(),
			"WeatherIcon":     icon,
			"IconPhrase":      text,
			"HasPrecipitation": p.Data.Next1 != nil && p.Data.Next1.Details.PrecipitationAmount > 0.05,
			"IsDaylight":      day,
			"Temperature":     map[string]any{"Value": round1(t), "Unit": "C", "UnitType": 17},
			"RealFeelTemperature": map[string]any{"Value": round1(t), "Unit": "C", "UnitType": 17},
			"PrecipitationProbability": 0,
			"RainProbability":          0,
			"SnowProbability":          0,
			"IceProbability":           0,
			"CloudCover":               0,
			"Wind": map[string]any{
				"Direction": map[string]any{"Degrees": 0, "Localized": "北", "English": "N"},
				"Speed":     flatVal(0, "km/h", 7),
			},
			"WindGust":               map[string]any{"Speed": flatVal(0, "km/h", 7)},
			"UVIndex":                5,
			"Visibility":             flatVal(16, "km", 6),
			"Ceiling":                flatVal(3000, "m", 7),
			"DewPoint":               flatVal(t-5, "C", 17),
			"WetBulbTemperature":     flatVal(t, "C", 17),
			"TotalLiquid":            flatVal(0, "mm", 3),
			"Rain":                   flatVal(0, "mm", 3),
			"Snow":                   flatVal(0, "cm", 4),
			"Ice":                    flatVal(0, "mm", 3),
			"HoursOfPrecipitation":   0,
			"HoursOfRain":            0,
			"HoursOfSnow":            0,
			"HoursOfIce":             0,
			"MobileLink": "http://www.accuweather.com/",
			"Link":       "http://www.accuweather.com/",
		})
		if len(out) >= n {
			break
		}
	}
	return out
}
