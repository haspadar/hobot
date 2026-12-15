package hobot

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestOperationValidationDoesNotMutateInput(t *testing.T) {
	for _, input := range []string{
		`{"request":{"url":"http://fixture.invalid"},"idle_timeout_ms":0,"retry":false}`,
		`{"requests":[{"url":"http://fixture.invalid/a"},{"url":"http://fixture.invalid/b"}]}`,
		`{"mode":"browser","request":{"url":"http://fixture.invalid"}}`,
		`{"request":{"url":"http://fixture.invalid"},"retry_policy":{"attempts":2,"backoff_ms":1,"errors":[]}}`,
		`{"request":{"url":"http://fixture.invalid"},"retry_policy":{"attempts":2,"backoff_ms":1,"redirect_hosts":["FIXTURE.INVALID."]}}`,
	} {
		t.Run(input, func(t *testing.T) {
			var operation Operation
			if err := json.Unmarshal([]byte(input), &operation); err != nil {
				t.Fatal(err)
			}
			before, err := json.Marshal(operation)
			if err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := operation.validate(); err != nil {
					t.Fatal(err)
				}
			}
			after, err := json.Marshal(operation)
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Fatalf("validation changed input: %s -> %s", before, after)
			}
		})
	}
}

func TestOperationPreparedRoundtrip(t *testing.T) {
	for _, input := range []string{
		`{"request":{"url":"http://fixture.invalid"},"idle_timeout_ms":0,"retry":false}`,
		`{"requests":[{"url":"http://fixture.invalid/a"},{"url":"http://fixture.invalid/b"}]}`,
		`{"mode":"browser","request":{"url":"http://fixture.invalid"},"retry_policy":{"attempts":2,"backoff_ms":1,"errors":[]}}`,
		`{"request":{"url":"http://fixture.invalid"},"retry_policy":{"attempts":2,"backoff_ms":1,"errors":[]},"overall_timeout_ms":1000}`,
	} {
		t.Run(input, func(t *testing.T) {
			operation, err := decodeOperation(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := operation.validate(); err != nil {
					t.Fatal(err)
				}
				encoded, err := json.Marshal(operation)
				if err != nil {
					t.Fatal(err)
				}
				next, err := decodeOperation(strings.NewReader(string(encoded)))
				if err != nil {
					t.Fatalf("roundtrip %s: %v", encoded, err)
				}
				if !reflect.DeepEqual(operation.Requests, next.Requests) || !reflect.DeepEqual(operation.RetryPolicy, next.RetryPolicy) || operation.Retry != next.Retry || operation.IdleTimeoutMS != next.IdleTimeoutMS || operation.TimeoutMS != next.TimeoutMS || operation.OverallTimeoutMS != next.OverallTimeoutMS || operation.AttemptTimeoutMS != next.AttemptTimeoutMS {
					t.Fatalf("roundtrip changed execution: %s", encoded)
				}
				operation = next
			}
		})
	}
}

func TestPreparedOperationRevalidatesCurrentRequest(t *testing.T) {
	operation, err := decodeOperation(strings.NewReader(`{"request":{"url":"http://fixture.invalid"}}`))
	if err != nil {
		t.Fatal(err)
	}
	operation.Requests[0].URL = "invalid"
	if err := operation.validate(); err == nil {
		t.Fatal("invalid current URL accepted")
	}
}

func TestPreparedOperationHasOneRequestForm(t *testing.T) {
	for _, input := range []string{
		`{"request":{"url":"http://fixture.invalid"}}`,
		`{"requests":[{"url":"http://fixture.invalid/a"},{"url":"http://fixture.invalid/b"}]}`,
	} {
		var operation Operation
		if err := json.Unmarshal([]byte(input), &operation); err != nil {
			t.Fatal(err)
		}
		prepared, err := prepareOperation(operation)
		if err != nil {
			t.Fatal(err)
		}
		if prepared.operation.Request != nil || len(prepared.operation.Requests) == 0 {
			t.Fatalf("noncanonical operation: %+v", prepared.operation)
		}
	}
}

func TestPreparedOperationSerializesCurrentRequest(t *testing.T) {
	operation, err := decodeOperation(strings.NewReader(`{"request":{"url":"http://fixture.invalid/pear"}}`))
	if err != nil {
		t.Fatal(err)
	}
	operation.Requests[0].URL = "http://fixture.invalid/plum"
	encoded, err := json.Marshal(operation)
	if err != nil {
		t.Fatal(err)
	}
	var roundtrip Operation
	if err := json.Unmarshal(encoded, &roundtrip); err != nil {
		t.Fatal(err)
	}
	if roundtrip.Request == nil || roundtrip.Requests != nil || roundtrip.Request.URL != operation.Requests[0].URL {
		t.Fatalf("wire form lost current fields: %s", encoded)
	}
}
