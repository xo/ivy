package vsd

import (
	"encoding/binary"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// A binary file keeps a row of the section Field in a chunk of the type
// 0xa1. Its data holds the unit code of the value at 7, then the ID of a
// name of the name list of the shape for a string, or the value in 8 bytes
// for a number or a date. The ID of the name that holds the format picture
// of the field is at 18. The blocks of the formulas of the cells follow:
// the cell 0 is Value and the cell 2 is Format. A Format of a built-in
// picture is FIELDPICTURE(n), and its name is "esc(n)". A Format of a
// picture of its own is the string of the picture. The formula of Format
// comes before the name, because the name is not always there.
//
// The package formats the value with the picture, as Visio shows the
// field, and writes the text into the cell Value. A file of Office Open
// XML keeps that text in the text of the shape, and the package vsdx shows
// it in the same way. The pictures follow the format pictures of the
// FORMAT function of Visio, with the formats of the United States. The
// value is the result of the formula of Value when Visio saved the file.
// The package does not evaluate that formula again: its functions, such as
// the creation date of the document, have IDs that no document describes.

// The unit codes of the values of the cells, as the Visio API names them.
const (
	unitPercent     = 33
	unitDate        = 40
	unitInches      = 65
	unitAngle       = 80
	unitDegrees     = 81
	unitDMS         = 82
	unitRadians     = 83
	unitCurrency    = 111
	unitString      = 0xe8
	unitDrawing     = 64
	unitCentimeters = 69
)

// fieldBlockStart is the offset of the blocks of the formulas of a field,
// for Visio 6 and for Visio 11.
var fieldBlockStart = [2]int{36, 54}

// The tokens of the formula of a Format.
const (
	tokString      = 0x60
	fieldPictureFn = 0x400000c2
)

// field is a row of the section Field as its chunk gives it.
type field struct {
	unit int
	num  float64
	// str is the ID of the name of a string value, and format the ID of the
	// name of the picture, or -1.
	str, format int
	// picture is the picture of the formula of Format, or "", and code the
	// argument of FIELDPICTURE, or -1.
	picture string
	code    int
}

// readField reads the data of a chunk of a row of the section Field.
func readField(data []byte, version int) (field, bool) {
	f := field{str: -1, format: -1, code: -1}
	if len(data) < 16 {
		return f, false
	}
	f.unit = int(data[7])
	if f.unit == unitString {
		f.str = int(int32(binary.LittleEndian.Uint32(data[8:])))
	} else {
		v, ok := readF64(data, 8)
		if !ok {
			return f, false
		}
		f.num = v
	}
	if len(data) >= 22 {
		f.format = int(int32(binary.LittleEndian.Uint32(data[18:])))
	}
	start := fieldBlockStart[0]
	if version > 6 {
		start = fieldBlockStart[1]
	}
	for b := data[min(start, len(data)):]; len(b) >= 6; {
		n := int(binary.LittleEndian.Uint32(b))
		if n < 6 || n > len(b) {
			break
		}
		if b[4] == 2 && b[5] == 2 {
			f.readFormat(b[6:n], version)
		}
		b = b[n:]
	}
	return f, true
}

// readFormat reads the tokens of the formula of the cell Format: a string,
// or FIELDPICTURE of an integer.
func (f *field) readFormat(b []byte, version int) {
	switch {
	case len(b) >= 8 && b[0] == tokInt && b[3] == tokCall && binary.LittleEndian.Uint32(b[4:]) == fieldPictureFn:
		f.code = int(binary.LittleEndian.Uint16(b[1:]))
	case len(b) >= 2 && b[0] == tokString:
		n := int(b[1])
		s := b[2:]
		if version > 6 {
			s = s[:min(2*n, len(s))&^1]
			u := make([]uint16, len(s)/2)
			for i := range u {
				u[i] = binary.LittleEndian.Uint16(s[2*i:])
			}
			f.picture = strings.TrimRight(string(utf16.Decode(u)), "\x00")
		} else {
			f.picture = strings.TrimRight(string(s[:min(n, len(s))]), "\x00")
		}
	}
}

// text returns the text of the field, with the names of the name list of
// its shape, and its picture.
// The formula of Format comes first, then the name of the picture.
func (f field) text(names map[int]string) (string, string) {
	pic := f.picture
	if pic == "" && f.code >= 0 {
		pic = "esc(" + strconv.Itoa(f.code) + ")"
	}
	if p, ok := names[f.format]; ok && pic == "" && f.format >= 0 {
		pic = p
	}
	if f.unit == unitString {
		return formatString(names[f.str], builtinPicture(pic)), pic
	}
	return strings.TrimSpace(formatValue(f.num, f.unit, pic)), pic
}

// builtinPicture returns the picture of a built-in format "esc(n)", the
// format n of FIELDPICTURE, or pic itself.
func builtinPicture(pic string) string {
	s, ok := strings.CutPrefix(strings.TrimSpace(pic), "esc(")
	if !ok {
		return pic
	}
	n, err := strconv.Atoi(strings.TrimSuffix(s, ")"))
	if err != nil {
		return pic
	}
	if p, ok := fieldPictures[n]; ok {
		return p
	}
	if n >= 200 && n < 300 {
		return "{<" + strconv.Itoa(n) + ">}"
	}
	return ""
}

// fieldPictures maps the formats of FIELDPICTURE to their pictures.
var fieldPictures = map[int]string{
	0: "0.####", 1: "0.#### u", 2: "0", 3: "0 u", 4: "0.0", 5: "0.0 u",
	6: "0.00", 7: "0.00 u", 8: "0.000", 9: "0.000 u",
	11: "<,rad>0.#### u", 12: "<,deg>0.# u",
	20: "ddddd", 21: "dddddd", 22: "{{M/d/yy}}", 23: "{{MM/dd/yy}}",
	24: "{{MMM d, yyyy}}", 25: "{{MMMM d, yyyy}}", 26: "{{d/M/yy}}",
	27: "{{dd/MM/yy}}", 28: "{{d MMM, yyyy}}", 29: "{{d MMMM, yyyy}}",
	30: "T", 31: "{{h:mm}}", 32: "{{hh:mm}}", 33: "{{H:mm}}", 34: "{{HH:mm}}",
	35: "{{h:mm tt}}", 36: "{{hh:mm tt}}", 37: "@", 38: "@-", 39: "@+",
}

// msoPictures maps the date formats of Office, which a picture names as
// {<n>}, to their pictures in the United States.
var msoPictures = map[int]string{
	200: "M/d/yyyy", 201: "dddd, MMMM d, yyyy", 202: "MMMM d, yyyy",
	203: "M/d/yy", 204: "yyyy-MM-dd", 211: "M/d/yyyy h:mm tt",
	212: "M/d/yyyy h:mm:ss tt", 213: "h:mm tt", 214: "h:mm:ss tt",
	215: "H:mm", 216: "H:mm:ss",
}

// formatString formats a string with the picture @, @+ for the capital
// letters, or @- for the small letters.
func formatString(s, pic string) string {
	switch {
	case strings.Contains(pic, "@+"):
		return strings.ToUpper(s)
	case strings.Contains(pic, "@-"):
		return strings.ToLower(s)
	}
	return s
}

// formatValue formats the number v of the unit with the picture pic.
func formatValue(v float64, unit int, pic string) string {
	pic = builtinPicture(pic)
	if unit == unitDate || isDatePicture(pic) {
		t, ok := visioDate(v)
		if !ok {
			return ""
		}
		if !isDatePicture(pic) {
			// a date with a picture of a number shows the short date
			pic = "ddddd"
		}
		return formatDate(t, pic)
	}
	if unit == unitDMS {
		return formatDMS(v)
	}
	if pic == "" || strings.HasPrefix(pic, "@") {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return formatNumber(v, unit, pic)
}

// isDatePicture reports whether a picture formats a date or a time.
func isDatePicture(pic string) bool {
	switch pic {
	case "ddddd", "dddddd", "T", "C", "c":
		return true
	}
	return strings.Contains(pic, "{{") || strings.Contains(pic, "{<")
}

// formatDMS formats an angle in radians as degrees, minutes and seconds.
func formatDMS(v float64) string {
	sec := math.Round(math.Abs(v) * 180 / math.Pi * 3600)
	s := strconv.Itoa(int(sec/3600)) + " deg " + strconv.Itoa(int(math.Mod(sec, 3600)/60)) + " min " + strconv.Itoa(int(math.Mod(sec, 60))) + " sec"
	if v < 0 && sec > 0 {
		return "-" + s
	}
	return s
}

// visioDate returns the date of a value of Visio: the days since 30
// December 1899.
func visioDate(v float64) (time.Time, bool) {
	if v < -1e6 || v > 1e6 {
		return time.Time{}, false
	}
	d := time.Duration(math.Round(v * 86400))
	return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).Add(d * time.Second), true
}

// formatDate formats the date t with a picture: the text in {{ and }} is a
// picture of a date and a time, {<n>} is a date format of Office, ddddd is
// the short date, dddddd is the long date and T is the time. The rest is
// text.
func formatDate(t time.Time, pic string) string {
	switch pic {
	case "ddddd":
		return datePicture(t, "M/d/yyyy")
	case "dddddd":
		return datePicture(t, "dddd, MMMM d, yyyy")
	case "T":
		return datePicture(t, "h:mm:ss tt")
	case "C", "c":
		return datePicture(t, "M/d/yyyy h:mm:ss tt")
	}
	var sb strings.Builder
	for len(pic) > 0 {
		switch {
		case strings.HasPrefix(pic, "{{"):
			end := strings.Index(pic, "}}")
			if end < 0 {
				end = len(pic)
			}
			sb.WriteString(datePicture(t, pic[2:end]))
			pic = pic[min(end+2, len(pic)):]
		case strings.HasPrefix(pic, "{<"):
			end := strings.Index(pic, ">}")
			if end < 0 {
				end = len(pic)
			}
			n, _ := strconv.Atoi(pic[2:end])
			p, ok := msoPictures[n]
			if !ok {
				p = msoPictures[200]
			}
			sb.WriteString(datePicture(t, p))
			pic = pic[min(end+2, len(pic)):]
		default:
			sb.WriteByte(pic[0])
			pic = pic[1:]
		}
	}
	return sb.String()
}

// datePicture formats the date t with the letters of a picture: d, M, y,
// h, H, m, s and t, as one or more letters. Text in quotes and a letter
// after \ are text.
func datePicture(t time.Time, pic string) string {
	var sb strings.Builder
	for i := 0; i < len(pic); {
		c := pic[i]
		switch c {
		case '"':
			end := strings.IndexByte(pic[i+1:], '"')
			if end < 0 {
				end = len(pic) - i - 1
			}
			sb.WriteString(pic[i+1 : i+1+end])
			i += end + 2
			continue
		case '\\':
			if i+1 < len(pic) {
				sb.WriteByte(pic[i+1])
			}
			i += 2
			continue
		}
		n := 1
		for i+n < len(pic) && pic[i+n] == c {
			n++
		}
		i += n
		hour12 := t.Hour() % 12
		if hour12 == 0 {
			hour12 = 12
		}
		switch c {
		case 'd':
			sb.WriteString(nameOrNumber(t.Day(), t.Weekday().String(), n))
		case 'M':
			sb.WriteString(nameOrNumber(int(t.Month()), t.Month().String(), n))
		case 'y':
			if n <= 2 {
				sb.WriteString(pad2(t.Year() % 100))
			} else {
				sb.WriteString(strconv.Itoa(t.Year()))
			}
		case 'h':
			sb.WriteString(padN(hour12, n))
		case 'H':
			sb.WriteString(padN(t.Hour(), n))
		case 'm':
			sb.WriteString(padN(t.Minute(), n))
		case 's':
			sb.WriteString(padN(t.Second(), n))
		case 't':
			ampm := "AM"
			if t.Hour() >= 12 {
				ampm = "PM"
			}
			sb.WriteString(ampm[:min(n, 2)])
		default:
			sb.WriteString(strings.Repeat(string(c), n))
		}
	}
	return sb.String()
}

// nameOrNumber formats a day or a month for a run of n letters: 1 or 2
// letters give the number v, 3 letters give the short name and 4 or more
// give the name.
func nameOrNumber(v int, name string, n int) string {
	switch {
	case n <= 2:
		return padN(v, n)
	case n == 3:
		return name[:3]
	}
	return name
}

// pad2 formats v with 2 digits at least.
func pad2(v int) string {
	return padN(v, 2)
}

// padN formats v with 2 digits at least when n is 2 or more.
func padN(v, n int) string {
	if n >= 2 && v < 10 && v >= 0 {
		return "0" + strconv.Itoa(v)
	}
	return strconv.Itoa(v)
}

// units maps a unit code to the abbreviation of the unit and to the factor
// from the internal unit of the value: inches for a length, radians for an
// angle and days for a duration.
var units = map[int]struct {
	abbr  string
	scale float64
}{
	unitPercent: {"%", 100},
	43:          {"ew.", 1.0 / 7}, 44: {"ed.", 1}, 45: {"eh.", 24}, 46: {"em.", 24 * 60}, 47: {"es.", 24 * 60 * 60},
	50: {"pt", 72}, 51: {"p", 6}, 53: {"d", 203.2 / 3}, 54: {"c", 203.2 / 36},
	63: {"in", 1}, unitDrawing: {"in", 1}, unitInches: {"in", 1}, 66: {"ft", 1.0 / 12},
	68: {"mi", 1.0 / 63360}, unitCentimeters: {"cm", 2.54}, 70: {"mm", 25.4}, 71: {"m", 0.0254},
	72: {"km", 0.0000254}, 73: {"in", 1}, 74: {"mi", 1.0 / 63360}, 75: {"yd", 1.0 / 36},
	76:        {"nm.", 1 / 72913.386},
	unitAngle: {"deg", 180 / math.Pi}, unitDegrees: {"deg", 180 / math.Pi}, unitRadians: {"rad", 1},
	unitCurrency: {"$", 1},
}

// unitNames maps the name of a unit of a picture, such as <,cm>, to its
// unit code.
var unitNames = map[string]int{
	"%": unitPercent, "in": unitInches, "inch": unitInches, "ft": 66, "feet": 66,
	"mi": 68, "cm": unitCentimeters, "mm": 70, "m": 71, "km": 72, "yd": 75,
	"pt": 50, "p": 51, "deg": unitDegrees, "rad": unitRadians, "$": unitCurrency,
}

// formatNumber formats the number v of the unit with a picture of a number:
// <,unit> converts the value to the unit, the first run of 0, #, the comma
// and the point formats the number, u and U write the abbreviation of the
// unit, and % multiplies the number by 100. Text in quotes and a letter
// after \ are text.
func formatNumber(v float64, unit int, pic string) string {
	if strings.HasPrefix(pic, "<") {
		if end := strings.IndexByte(pic, '>'); end > 0 {
			name := pic[1:end]
			if i := strings.IndexByte(name, ','); i >= 0 {
				name = name[i+1:]
			}
			if u, ok := unitNames[strings.ToLower(strings.TrimSpace(name))]; ok {
				unit = u
			}
			pic = pic[end+1:]
		}
	}
	u, ok := units[unit]
	if ok {
		v *= u.scale
	}
	if unit != unitPercent && strings.Contains(pic, "%") {
		v *= 100
	}
	var sb strings.Builder
	done := false
	for i := 0; i < len(pic); {
		c := pic[i]
		switch {
		case c == '"':
			end := strings.IndexByte(pic[i+1:], '"')
			if end < 0 {
				end = len(pic) - i - 1
			}
			sb.WriteString(pic[i+1 : i+1+end])
			i += end + 2
		case c == '\\':
			if i+1 < len(pic) {
				sb.WriteByte(pic[i+1])
			}
			i += 2
		case !done && (c == '0' || c == '#' || c == '.' || c == ','):
			j := i
			for j < len(pic) && strings.IndexByte("0#.,", pic[j]) >= 0 {
				j++
			}
			sb.WriteString(numberPicture(v, pic[i:j]))
			done = true
			i = j
		case c == 'u' || c == 'U':
			// a run of u or U writes the abbreviation once
			for i < len(pic) && (pic[i] == 'u' || pic[i] == 'U') {
				i++
			}
			if !ok {
				continue
			}
			abbr := u.abbr
			if c == 'U' {
				abbr = strings.ToUpper(abbr)
			}
			if abbr == "%" {
				// the percent sign follows the number
				s := strings.TrimRight(sb.String(), " ")
				sb.Reset()
				sb.WriteString(s)
			}
			sb.WriteString(abbr)
		default:
			sb.WriteByte(c)
			i++
		}
	}
	if !done {
		return strconv.FormatFloat(v, 'f', -1, 64) + sb.String()
	}
	return sb.String()
}

// maxPictureDigits bounds the digits of a picture of a number. A float64
// has 17 significant digits, and a longer picture only pads with 0.
const maxPictureDigits = 64

// numberPicture formats v with a picture of 0, #, the comma and the point:
// a 0 is a digit that the number always shows, and a # one that it shows
// only when it is not 0. A comma groups the thousands. The picture shows
// maxPictureDigits digits at most on each side of the point.
func numberPicture(v float64, pic string) string {
	intPart, fracPart, _ := strings.Cut(pic, ".")
	minDec := min(strings.Count(fracPart, "0"), maxPictureDigits)
	maxDec := min(minDec+strings.Count(fracPart, "#"), maxPictureDigits)
	minInt := min(strings.Count(intPart, "0"), maxPictureDigits)
	s := strconv.FormatFloat(math.Abs(v), 'f', maxDec, 64)
	ip, fp, _ := strings.Cut(s, ".")
	fp = fp[:max(len(strings.TrimRight(fp, "0")), min(minDec, len(fp)))]
	if ip == "0" && minInt == 0 {
		ip = ""
	}
	if len(ip) < minInt {
		ip = strings.Repeat("0", minInt-len(ip)) + ip
	}
	if strings.Contains(intPart, ",") && len(ip) > 3 {
		var g strings.Builder
		head := len(ip) % 3
		if head == 0 {
			head = 3
		}
		g.WriteString(ip[:head])
		for i := head; i < len(ip); i += 3 {
			g.WriteByte(',')
			g.WriteString(ip[i : i+3])
		}
		ip = g.String()
	}
	out := ip
	if fp != "" {
		out += "." + fp
	}
	if out == "" {
		out = "0"
	}
	if v < 0 && strings.Trim(out, "0.,") != "" {
		out = "-" + out
	}
	return out
}
