// Command pressure-import converts local FHIR R4 Observation NDJSON to one
// offline sync request. It has no network or credential handling.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"strconv"

	"github.com/Automaat/doctorine/backend-go/internal/httputil"
	"github.com/Automaat/doctorine/backend-go/internal/journal"
)

type request struct {
	Account   int                `json:"account_id"`
	Cursor    int64              `json:"cursor"`
	Pressures []journal.Pressure `json:"pressures"`
}

type concept struct {
	Coding []struct {
		System  string `json:"system"`
		Code    string `json:"code"`
		Display string `json:"display"`
	} `json:"coding"`
	Text string `json:"text"`
}

func (c concept) loinc() string {
	var result string
	for _, v := range c.Coding {
		if v.System != "http://loinc.org" {
			continue
		}
		if result != "" || v.Code == "" {
			return ""
		}
		result = v.Code
	}
	return result
}

type reference struct {
	Reference string `json:"reference"`
	Display   string `json:"display"`
}

type observation struct {
	ResourceType string `json:"resourceType"`
	ID           string `json:"id"`
	Meta         struct {
		VersionID   string   `json:"versionId"`
		Profile     []string `json:"profile"`
		LastUpdated string   `json:"lastUpdated"`
	} `json:"meta"`
	Status            string          `json:"status"`
	Subject           reference       `json:"subject"`
	Device            reference       `json:"device"`
	Code              concept         `json:"code"`
	EffectiveDateTime string          `json:"effectiveDateTime"`
	Category          json.RawMessage `json:"category"`
	Identifier        json.RawMessage `json:"identifier"`
	Text              json.RawMessage `json:"text"`
	Component         []struct {
		Code          concept `json:"code"`
		ValueQuantity struct {
			Value  *float64 `json:"value"`
			System string   `json:"system"`
			Code   string   `json:"code"`
			Unit   string   `json:"unit"`
		} `json:"valueQuantity"`
	} `json:"component"`
}

var (
	fhirID     = regexp.MustCompile("^[A-Za-z0-9.-]{1,64}$")
	errInvalid = errors.New("invalid or unsupported monitor export")
)

func (o observation) reading(monitor string) (journal.Pressure, error) {
	if o.ResourceType != "Observation" || !fhirID.MatchString(o.ID) || o.Code.loinc() != "85354-9" ||
		(o.Status != "final" && o.Status != "amended" && o.Status != "corrected") {
		return journal.Pressure{}, errInvalid
	}
	revision := int64(1)
	if o.Meta.VersionID != "" {
		n, err := strconv.ParseInt(o.Meta.VersionID, 10, 32)
		if err != nil || n < 1 || strconv.FormatInt(n, 10) != o.Meta.VersionID {
			return journal.Pressure{}, errInvalid
		}
		revision = n
	}
	digest := sha256.Sum256([]byte(monitor + "/" + o.ID))
	p := journal.Pressure{
		MonitorID: monitor, ReadingID: hex.EncodeToString(digest[:]),
		Revision: int32(revision), ObservedAt: o.EffectiveDateTime,
	}
	for _, c := range o.Component {
		q := c.ValueQuantity
		if q.Value == nil || q.System != "http://unitsofmeasure.org" {
			return journal.Pressure{}, errInvalid
		}
		var field **float64
		unit, display := "mm[Hg]", "mmHg"
		switch c.Code.loinc() {
		case "8480-6":
			field = &p.Systolic
		case "8462-4":
			field = &p.Diastolic
		case "8867-4":
			field, unit, display = &p.Pulse, "/min", "bpm"
		default:
			return journal.Pressure{}, errInvalid
		}
		if *field != nil || q.Code != unit || (q.Unit != "" && q.Unit != unit && q.Unit != display) {
			return journal.Pressure{}, errInvalid
		}
		*field = q.Value
	}
	if !p.Valid() {
		return journal.Pressure{}, errInvalid
	}
	return p, nil
}

func convert(input io.Reader, account int, cursor int64, monitor string) ([]byte, error) {
	if account < 1 || account > 2147483647 || cursor < 0 {
		return nil, errInvalid
	}
	b := request{Account: account, Cursor: cursor}
	seen := map[string]journal.Pressure{}
	scanner := bufio.NewScanner(input)
	var subject, device string
	for scanner.Scan() {
		raw := scanner.Bytes()
		var o observation
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if !httputil.ValidUploadJSON(raw) || d.Decode(&o) != nil || o.Subject.Reference == "" {
			return nil, errInvalid
		}
		if len(seen) == 0 {
			subject, device = o.Subject.Reference, o.Device.Reference
		}
		if o.Subject.Reference != subject || o.Device.Reference != device {
			return nil, errInvalid
		}
		p, err := o.reading(monitor)
		if err != nil {
			return nil, err
		}
		if old, ok := seen[p.ReadingID]; ok {
			if !reflect.DeepEqual(old, p) {
				return nil, errInvalid
			}
			continue
		}
		seen[p.ReadingID] = p
		b.Pressures = append(b.Pressures, p)
		if len(seen) > 100 {
			return nil, errInvalid
		}
	}
	if scanner.Err() != nil || len(seen) == 0 {
		return nil, errInvalid
	}
	raw, err := json.Marshal(b)
	if err != nil || len(raw) > 64<<10 {
		return nil, errInvalid
	}
	return raw, nil
}

func main() {
	account := flag.Int("account", 0, "approved account number")
	cursor := flag.Int64("cursor", -1, "confirmed client cursor")
	monitor := flag.String("monitor", "", "stable local monitor UUIDv4")
	output := flag.String("out", "", "new private request file")
	flag.Parse()
	raw, err := convert(os.Stdin, *account, *cursor, *monitor)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Check account, cursor, monitor ID and FHIR observation format.")
		os.Exit(1)
	}
	f, err := os.OpenFile(*output, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Choose a new writable output file.")
		os.Exit(1)
	}
	_, err = f.Write(raw)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		fmt.Fprintln(os.Stderr, "Write failed. Discard the incomplete output.")
		os.Exit(1)
	}
}
