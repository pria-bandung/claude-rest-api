package api

import (
	"encoding/base64"
	"errors"
	"testing"
)

func TestCursorRoundTrip(t *testing.T) {
	for _, id := range []int64{1, 42, 1_000_000} {
		got, err := decodeCursor(encodeCursor(id))
		if err != nil {
			t.Fatalf("decode(encode(%d)): %v", id, err)
		}
		if got != id {
			t.Errorf("round-trip = %d, want %d", got, id)
		}
	}
}

func TestDecodeCursor_EmptyMeansStart(t *testing.T) {
	got, err := decodeCursor("")
	if err != nil || got != 0 {
		t.Errorf("decode(\"\") = (%d, %v), want (0, nil)", got, err)
	}
}

func TestDecodeCursor_ValidBase64NonNumeric(t *testing.T) {
	token := base64.StdEncoding.EncodeToString([]byte("not-a-number"))
	if _, err := decodeCursor(token); !errors.Is(err, errBadCursor) {
		t.Errorf("expected errBadCursor for non-numeric payload, got %v", err)
	}
}

func TestParseLimit(t *testing.T) {
	cases := []struct {
		in      string
		want    int
		wantErr bool
	}{
		{"", defaultLimit, false},
		{"50", 50, false},
		{"100", 100, false},
		{"0", 0, true},
		{"101", 0, true},
		{"-1", 0, true},
		{"abc", 0, true},
	}
	for _, c := range cases {
		got, err := parseLimit(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("parseLimit(%q): expected error", c.in)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("parseLimit(%q) = (%d, %v), want (%d, nil)", c.in, got, err, c.want)
		}
	}
}
