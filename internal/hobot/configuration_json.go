package hobot

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
)

// Schema types distinguish case-insensitive struct fields from user-owned map
// keys. Walk tokens before decoding so duplicate keys and null array elements
// cannot silently disappear through encoding/json's merge and zero-value rules.
func checkConfigurationJSON(data []byte, schema reflect.Type) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if len(bytes.TrimSpace(data)) == 0 || bytes.TrimSpace(data)[0] != '{' {
		return errors.New("config requires a JSON object")
	}
	if err := checkConfigurationValue(decoder, schema); err != nil {
		return errors.New("config requires objects without null or duplicate fields")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("config must contain one JSON object")
	}
	return nil
}

func checkConfigObject(data []byte) error {
	return checkConfigurationJSON(data, reflect.TypeFor[configuration]())
}

func checkConfigurationValue(decoder *json.Decoder, schema reflect.Type) error {
	for schema != nil && schema.Kind() == reflect.Pointer {
		schema = schema.Elem()
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token == nil {
		return errors.New("null value")
	}
	switch token {
	case json.Delim('{'):
		seen := make(map[string]bool)
		for decoder.More() {
			token, err := decoder.Token()
			if err != nil {
				return err
			}
			name, ok := token.(string)
			if !ok {
				return errors.New("expected field")
			}
			key := name
			var child reflect.Type
			if schema != nil {
				switch schema.Kind() {
				case reflect.Map:
					child = schema.Elem()
				case reflect.Struct:
					key = strings.ToLower(name)
					for i := range schema.NumField() {
						field := schema.Field(i)
						fieldName := strings.Split(field.Tag.Get("json"), ",")[0]
						if field.IsExported() && strings.EqualFold(fieldName, name) {
							child = field.Type
							key = fieldName
							break
						}
					}
				}
			}
			if seen[key] {
				return errors.New("duplicate field")
			}
			seen[key] = true
			if err := checkConfigurationValue(decoder, child); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
	case json.Delim('['):
		var child reflect.Type
		if schema != nil && (schema.Kind() == reflect.Slice || schema.Kind() == reflect.Array) {
			child = schema.Elem()
		}
		for decoder.More() {
			if err := checkConfigurationValue(decoder, child); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
	}
	return err
}
