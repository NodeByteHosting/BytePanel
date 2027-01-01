package phpstr

import "strings"

type Float float64

func (f Float) MarshalJSON() ([]byte, error) {
	return []byte(f.JSON()), nil
}

func (f Float) JSON() string {
	s := JSONEncode(float64(f))
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}
