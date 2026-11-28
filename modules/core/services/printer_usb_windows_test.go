//go:build windows

package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenUSBPrinter_Nonexistent(t *testing.T) {
	_, err := openUSBPrinter("NutrixPOS-Nonexistent-Printer")
	require.Error(t, err)
}

func TestListUSBPrinters_Windows(t *testing.T) {
	printers, err := listUSBPrinters()
	require.NoError(t, err)
	assert.NotNil(t, printers)
}

func TestWindowsPrinter_WriteEmpty(t *testing.T) {
	printer := &windowsPrinter{}

	written, err := printer.Write(nil)
	require.NoError(t, err)
	assert.Zero(t, written)
}
