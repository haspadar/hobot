package hobot

import "encoding/json"

// An explicit idle zero must survive diagnostic exports and subsequent decoding.
func (o Operation) MarshalJSON() ([]byte, error) {
	o = o.wireOperation()
	if o.selectedRoute {
		o.Proxy = ""
	}
	type operationJSON Operation
	// A default timeout must not become an explicit timeout alongside overall_timeout_ms.
	if o.OverallTimeoutMS > 0 && !o.timeoutSet {
		o.TimeoutMS = 0
	}
	// Preserve explicit empty values when replaying a direct operation.
	var proxy *string
	if o.directRoute || o.Proxy != "" {
		proxy = &o.Proxy
	}
	var idle *int
	if o.idleTimeoutSet || o.IdleTimeoutMS != 0 {
		idle = &o.IdleTimeoutMS
	}
	return json.Marshal(struct {
		operationJSON
		Proxy         *string `json:"proxy,omitempty"`
		IdleTimeoutMS *int    `json:"idle_timeout_ms,omitempty"`
	}{operationJSON(o), proxy, idle})
}
