//go:build !windows

package services

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/nutrixpos/pos/internal/testutil"
	"github.com/nutrixpos/pos/modules/core/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenPrinter_Validation(t *testing.T) {
	_, err := openPrinter(models.PrinterSettings{})
	assert.Error(t, err)

	_, err = openPrinter(models.PrinterSettings{ConnectionType: models.PrinterConnectionTypeUSB})
	assert.Error(t, err)

	_, err = openPrinter(models.PrinterSettings{Host: "127.0.0.1:1"})
	assert.Error(t, err)
}

func TestOpenPrinter_USBDevicePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lp0")
	require.NoError(t, os.WriteFile(path, nil, 0o600))

	conn, err := openPrinter(models.PrinterSettings{
		ConnectionType: models.PrinterConnectionTypeUSB,
		Name:           path,
	})
	require.NoError(t, err)

	_, err = conn.Write([]byte("hello"))
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(data))
}

func TestOpenPrinter_USBCUPS(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "out.bin")
	lp := filepath.Join(dir, "lp")

	script := "#!/bin/sh\ncat > \"" + output + "\"\n"
	require.NoError(t, os.WriteFile(lp, []byte(script), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	conn, err := openPrinter(models.PrinterSettings{
		ConnectionType: models.PrinterConnectionTypeUSB,
		Name:           "TestQueue",
	})
	require.NoError(t, err)

	_, err = conn.Write([]byte("receipt"))
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	data, err := os.ReadFile(output)
	require.NoError(t, err)
	assert.Equal(t, "receipt", string(data))
}

func TestListAvailablePrinters(t *testing.T) {
	result, err := ListAvailablePrinters()
	require.NoError(t, err)
	assert.NotEmpty(t, result.OS)
	assert.NotNil(t, result.Printers)
	assert.NotNil(t, result.Browsers)
}

func TestCupsPrinter_CloseFailures(t *testing.T) {
	dir := t.TempDir()
	lp := filepath.Join(dir, "lp")
	require.NoError(t, os.WriteFile(lp, []byte("#!/bin/sh\nexit 1\n"), 0o755))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	conn, err := openPrinter(models.PrinterSettings{
		ConnectionType: models.PrinterConnectionTypeUSB,
		Name:           "FailingQueue",
	})
	require.NoError(t, err)
	assert.Error(t, conn.Close())

	// Jobs that write to stderr surface that message in the returned error.
	require.NoError(t, os.WriteFile(lp, []byte("#!/bin/sh\necho boom >&2\nexit 1\n"), 0o755))

	conn, err = openPrinter(models.PrinterSettings{
		ConnectionType: models.PrinterConnectionTypeUSB,
		Name:           "FailingQueue",
	})
	require.NoError(t, err)
	err = conn.Close()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")
}

func TestCupsPrinter_CloseStdinError(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = r.Close() }()
	require.NoError(t, w.Close())

	// An unstarted command makes Wait return an error instead of panicking.
	printer := &cupsPrinter{stdin: w, cmd: exec.Command("true")}
	assert.Error(t, printer.Close())
}

func TestOpenUSBPrinter_LpNotFound(t *testing.T) {
	t.Setenv("PATH", "")

	_, err := openUSBPrinter("Queue")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cups lp command not found")
}

func TestOpenUSBPrinter_StartFailure(t *testing.T) {
	dir := t.TempDir()
	lp := filepath.Join(dir, "lp")
	require.NoError(t, os.WriteFile(lp, []byte("#!/nonexistent/interpreter\n"), 0o755))
	t.Setenv("PATH", dir)

	_, err := openUSBPrinter("Queue")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to start cups print job")
}

func TestReceiptService_OpenCashDrawer_USB(t *testing.T) {
	device := filepath.Join(t.TempDir(), "lp0")
	require.NoError(t, os.WriteFile(device, nil, 0o600))

	svc := ReceiptService{Logger: testutil.NewLogger()}
	require.NoError(t, svc.OpenCashDrawer(models.PrinterSettings{
		ConnectionType: models.PrinterConnectionTypeUSB,
		Name:           device,
	}))

	data, err := os.ReadFile(device)
	require.NoError(t, err)
	assert.NotEmpty(t, data)
}

func TestListAvailablePrinters_ListerError(t *testing.T) {
	original := listPrinters
	t.Cleanup(func() { listPrinters = original })
	listPrinters = func() ([]string, error) { return nil, errors.New("boom") }

	_, err := ListAvailablePrinters()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "boom")
}

func TestListAvailablePrinters_NilNormalized(t *testing.T) {
	original := listPrinters
	t.Cleanup(func() { listPrinters = original })
	listPrinters = func() ([]string, error) { return nil, nil }

	discovery, err := ListAvailablePrinters()
	require.NoError(t, err)
	assert.NotEmpty(t, discovery.OS)
	assert.NotNil(t, discovery.Printers)
	assert.Empty(t, discovery.Printers)
}
