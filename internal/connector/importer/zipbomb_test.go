package importer

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"
)

// A small workbook that unpacks to more than the limit is refused instead of filling the disk.
// Nothing it unpacked stays behind.
func TestXLSXZipBombIsRefused(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	chunk := make([]byte, 1<<20)
	for _, name := range []string{"xl/worksheets/sheet1.xml", "xl/worksheets/sheet2.xml"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		for range maxUnzippedXLSX/len(chunk)/2 + 1 {
			if _, err := w.Write(chunk); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFinanzguruXLSX(bytes.NewReader(buf.Bytes()), "EUR"); err == nil || !strings.Contains(err.Error(), "unzip size") {
		t.Fatalf("a %d byte file that unpacks to over %d bytes must be refused by its size, got: %v", buf.Len(), maxUnzippedXLSX, err)
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatalf("a refused file left %d temporary files behind, first: %s", len(left), left[0].Name())
	}
}
