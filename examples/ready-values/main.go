// Run from the repository root; the only requests use an in-process offline handler.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"reflect"

	"github.com/haspadar/hobot/internal/hobot"
)

//go:embed extract-request.json
var operation []byte

//go:embed expected.json
var expected []byte

func main() {
	request := httptest.NewRequest("POST", "/extract", bytes.NewReader(operation))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	(&hobot.FetchHandler{}).ServeHTTP(response, request)
	var actual, want any
	if err := json.Unmarshal(response.Body.Bytes(), &actual); err != nil {
		panic(err)
	}
	if err := json.Unmarshal(expected, &want); err != nil {
		panic(err)
	}
	if response.Code != 200 || !reflect.DeepEqual(actual, want) {
		panic(response.Body.String())
	}
	fmt.Println("Verified offline HTTP ready text and JSON pointers")
}
