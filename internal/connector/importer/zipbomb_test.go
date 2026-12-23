package importer

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

// A small workbook that unpacks to more than the limit is refused instead of filling the disk.
func TestXLSXZipBombIsRefused(t *testing.T) {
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
}
