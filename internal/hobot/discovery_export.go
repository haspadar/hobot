package hobot

// Discovery operations are client recommendations, not diagnostic snapshots.
// All timings on this path come from request_defaults; solver allowances are
// added separately after this conversion. Keep ordinary Operation encoding intact.
func discoveryPublicOperation(o Operation) Operation {
	o = diagnosticPublicOperation(o)
	o.TimeoutMS, o.IdleTimeoutMS = 0, 0
	o.timeoutSet, o.idleTimeoutSet = false, false
	o.Retry = optionalBool{}
	return o
}
