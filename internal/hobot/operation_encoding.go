package hobot

import "encoding/json"

// An explicit idle zero must survive diagnostic exports and subsequent decoding.
func (o Operation) MarshalJSON() ([]byte, error) {
	o = o.wireOperation()
	type operationJSON Operation
	// A default timeout must not become an explicit timeout alongside overall_timeout_ms.
	if o.OverallTimeoutMS > 0 && !o.timeoutSet {
		o.TimeoutMS = 0
	}
	if o.idleTimeoutSet && o.IdleTimeoutMS == 0 {
		return json.Marshal(struct {
			operationJSON
			IdleTimeoutMS int `json:"idle_timeout_ms"`
		}{operationJSON(o), 0})
	}
	return json.Marshal(operationJSON(o))
}
