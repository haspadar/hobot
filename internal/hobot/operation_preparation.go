package hobot

import "slices"

// preparedOperation owns the canonical request list. The Operation adapter keeps
// Fetcher unchanged; the request form is restored only at the JSON/validation boundary.
type preparedOperation struct {
	operation Operation
}

// prepareOperation never mutates input, including request slices and retry host
// normalization. Re-preparing uses current values, never a saved snapshot.
func prepareOperation(input Operation) (preparedOperation, error) {
	input = input.wireOperation()
	operation := input
	operation.Requests = slices.Clone(input.Requests)
	if input.RetryPolicy != nil {
		policy := *input.RetryPolicy
		policy.Statuses = slices.Clone(policy.Statuses)
		policy.Errors = slices.Clone(policy.Errors)
		policy.RedirectHosts = slices.Clone(policy.RedirectHosts)
		operation.RetryPolicy = &policy
	}
	if err := operation.validatePrepared(); err != nil {
		return preparedOperation{}, err
	}
	operation.singleRequest = input.Request != nil
	operation.Request = nil
	return preparedOperation{operation: operation}, nil
}

// wireOperation reconstructs the accepted single-request spelling from current
// execution fields. It deliberately leaves malformed request lists invalid.
func (o Operation) wireOperation() Operation {
	if o.singleRequest && o.Request == nil && len(o.Requests) == 1 {
		request := o.Requests[0]
		o.Request = &request
		o.Requests = nil
	}
	o.singleRequest = false
	return o
}
