package domain

import "testing"

func TestCheck(t *testing.T) {
	s := Submission{Student: "s", Assignment: "hw"}
	for _, tc := range []struct {
		data []byte
		want bool
	}{{nil, false}, {[]byte{0}, true}, {[]byte("hello"), true}} {
		r := Check(s, tc.data)
		if r.Success != tc.want {
			t.Fatal(r)
		}
	}
}
func TestMetadata(t *testing.T) {
	for _, s := range []Submission{{}, {Student: "s"}, {Student: " ", Assignment: "a"}} {
		if s.Validate() == nil {
			t.Fatal("invalid metadata accepted")
		}
	}
}
