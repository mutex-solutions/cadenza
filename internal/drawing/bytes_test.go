package drawing

// Byte-oriented helpers keep exercising independent reads in the cost tests.
func Count(b []byte) int                     { s, _ := Read(b); return s.Count() }
func Words(b []byte) string                  { s, _ := Read(b); return s.Words() }
func Short(b []byte) string                  { s, _ := Read(b); return s.Short() }
func Dimensions(b []byte) (float64, float64) { s, _ := Read(b); return s.Dimensions() }
func Apply(b []byte, add, set []object, remove []string) ([]byte, error) {
	s, err := Read(b)
	if err != nil {
		return nil, err
	}
	return s.Apply(add, set, remove)
}
