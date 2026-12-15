package specmap

// mapSlice converts each element and keeps nil as nil, so a missing list
// stays missing in the JSON the adapters write.
func mapSlice[A, B any](in []A, f func(A) B) []B {
	if in == nil {
		return nil
	}
	out := make([]B, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}

// mapPtr converts the value a pointer points to; nil stays nil.
func mapPtr[A, B any](in *A, f func(A) B) *B {
	if in == nil {
		return nil
	}
	out := f(*in)
	return &out
}

// Result maps a use case's two-value answer, passing the error through:
// return specmap.Result(specmap.XToSpec)(svc.Call(ctx)).
func Result[A, B any](f func(A) B) func(A, error) (B, error) {
	return func(v A, err error) (B, error) { return f(v), err }
}
