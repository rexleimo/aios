package values

// Fault carries existing foreign exception identity through the closed value
// boundary. It is not an authority verdict or a replacement for owner errors.
type Fault struct {
	Name    string `json:"name"`
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
	Cause   error  `json:"-"`
}

func (e *Fault) Error() string { return e.Message }
func (e *Fault) Unwrap() error { return e.Cause }
