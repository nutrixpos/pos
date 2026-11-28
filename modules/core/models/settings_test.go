package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPrinterSettings_IsUSB(t *testing.T) {
	cases := []struct {
		name string
		conn string
		want bool
	}{
		{name: "usb", conn: PrinterConnectionTypeUSB, want: true},
		{name: "network", conn: PrinterConnectionTypeNetwork, want: false},
		{name: "empty defaults to network", conn: "", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, (PrinterSettings{ConnectionType: tc.conn}).IsUSB())
		})
	}
}
