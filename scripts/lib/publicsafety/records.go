package publicsafety

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
)

// The value a diagnostic shows when a record names nothing.
const unknown = "<unknown>"

const errRecordShape scanError = "scanner output did not match the expected record shape"

// record is the three fields of one scanner record. Nothing else survives.
type record struct {
	detector string
	file     string
	line     string
}

// blank reports whether the record names nothing at all.
func (r record) blank() bool {
	return strings.TrimSpace(r.detector+r.file+r.line) == ""
}

// parseRecords reads the scanner's stream of JSON values. A value that is not
// an object naming a detector is ignored. A stream that does not parse, or a
// record that holds another structure where a field is read, is refused.
func parseRecords(stream []byte) ([]record, error) {
	decoder := json.NewDecoder(bytes.NewReader(stream))
	decoder.UseNumber()
	var records []record
	for {
		var value any
		err := decoder.Decode(&value)
		if errors.Is(err, io.EOF) {
			return records, nil
		}
		if err != nil {
			return nil, errRecordShape
		}
		object, isObject := value.(map[string]any)
		if !isObject {
			continue
		}
		detector, named := object["DetectorName"]
		if !named {
			continue
		}
		parsed, ok := readRecord(detector, object["SourceMetadata"])
		if !ok {
			return nil, errRecordShape
		}
		records = append(records, parsed)
	}
}

// readRecord takes the detector, and the file and line from the metadata.
func readRecord(detector, metadata any) (record, bool) {
	filesystem, ok := field(metadata, "Data")
	if ok {
		filesystem, ok = field(filesystem, "Filesystem")
	}
	if !ok {
		return record{}, false
	}
	file, fileOK := field(filesystem, "file")
	line, lineOK := field(filesystem, "line")
	name, nameOK := cell(detector)
	where, whereOK := cell(orElse(file, unknown))
	number, numberOK := cell(orElse(line, json.Number("0")))
	if !fileOK || !lineOK || !nameOK || !whereOK || !numberOK {
		return record{}, false
	}
	return record{detector: name, file: where, line: number}, true
}

// field reads one key. A missing value stays missing; a value that is not an
// object has no keys.
func field(value any, key string) (any, bool) {
	if value == nil {
		return nil, true
	}
	object, isObject := value.(map[string]any)
	if !isObject {
		return nil, false
	}
	return object[key], true
}

// orElse replaces a missing or false value.
func orElse(value, fallback any) any {
	if value == nil || value == false {
		return fallback
	}
	return value
}

// cell renders one scalar on one line: a line break or a tab in a string is
// written as an escape.
func cell(value any) (string, bool) {
	switch typed := value.(type) {
	case nil:
		return "", true
	case bool:
		return strconv.FormatBool(typed), true
	case json.Number:
		return typed.String(), true
	case string:
		return strings.NewReplacer("\\", `\\`, "\t", `\t`, "\n", `\n`, "\r", `\r`, "\x00", "").Replace(typed), true
	default:
		return "", false
	}
}
