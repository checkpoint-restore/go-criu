package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/checkpoint-restore/go-criu/v8/crit"
	"github.com/checkpoint-restore/go-criu/v8/crit/images/utsns"
)

func TestEncodeImageDoesNotCreateOutputOnInvalidInput(t *testing.T) {
	testCases := []struct {
		name        string
		jsonContent string
		errContains string
	}{
		{
			name:        "malformed JSON",
			jsonContent: `{not valid json`,
			errContains: "error getting protobuf binding",
		},
		{
			name:        "missing magic",
			jsonContent: `{"entries": []}`,
			errContains: "error getting protobuf binding",
		},
		{
			name:        "unknown magic",
			jsonContent: `{"magic": "NONEXISTENT_MAGIC"}`,
			errContains: "error getting protobuf binding",
		},
		{
			name:        "invalid entry JSON",
			jsonContent: `{"magic": "UTSNS", "entries": [{"nodename": 12345}]}`,
			errContains: "error parsing JSON",
		},
		{
			name:        "missing required field",
			jsonContent: `{"magic": "UTSNS", "entries": [{"nodename": "only-nodename"}]}`,
			errContains: "error parsing JSON",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			inputPath := filepath.Join(dir, "input.json")
			outputPath := filepath.Join(dir, "output.img")
			if err := os.WriteFile(inputPath, []byte(tc.jsonContent), 0o600); err != nil {
				t.Fatal(err)
			}

			err := encodeImage(inputPath, outputPath)
			if err == nil || !strings.Contains(err.Error(), tc.errContains) {
				t.Fatalf("encodeImage() error = %v, want containing %q", err, tc.errContains)
			}
			if _, statErr := os.Stat(outputPath); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("output file stat error = %v, want %v", statErr, os.ErrNotExist)
			}
		})
	}
}

func TestEncodeImagePreservesExistingOutputOnInvalidInput(t *testing.T) {
	testCases := []struct {
		name        string
		jsonContent string
	}{
		{
			name:        "malformed JSON",
			jsonContent: `{not valid json`,
		},
		{
			name:        "invalid entry JSON",
			jsonContent: `{"magic": "UTSNS", "entries": [{"nodename": 12345}]}`,
		},
	}

	original := []byte("existing-checkpoint-image")
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			inputPath := filepath.Join(dir, "input.json")
			outputPath := filepath.Join(dir, "output.img")
			if err := os.WriteFile(inputPath, []byte(tc.jsonContent), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(outputPath, original, 0o600); err != nil {
				t.Fatal(err)
			}

			if err := encodeImage(inputPath, outputPath); err == nil {
				t.Fatal("encodeImage() error = nil, want non-nil")
			}
			got, err := os.ReadFile(outputPath)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, original) {
				t.Fatalf("output file content = %q, want %q", got, original)
			}
		})
	}
}

func TestEncodeImageValidJSON(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "utsns.json")
	outputPath := filepath.Join(dir, "utsns.img")
	jsonContent := `{"magic": "UTSNS", "entries": [{"nodename": "test-host", "domainname": "test-domain"}]}`
	if err := os.WriteFile(inputPath, []byte(jsonContent), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := encodeImage(inputPath, outputPath); err != nil {
		t.Fatalf("encodeImage() error = %v", err)
	}

	file, err := os.Open(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()

	entryType, err := GetEntryTypeFromImg(file)
	if err != nil {
		t.Fatal(err)
	}
	img, err := crit.New(file, nil, "", false, false).Decode(entryType)
	if err != nil {
		t.Fatal(err)
	}
	if img.Magic != "UTSNS" {
		t.Fatalf("decoded magic = %q, want %q", img.Magic, "UTSNS")
	}
	if len(img.Entries) != 1 {
		t.Fatalf("decoded entries = %d, want 1", len(img.Entries))
	}
	entry, ok := img.Entries[0].Message.(*utsns.UtsnsEntry)
	if !ok {
		t.Fatalf("decoded entry type = %T, want *utsns.UtsnsEntry", img.Entries[0].Message)
	}
	if entry.GetNodename() != "test-host" || entry.GetDomainname() != "test-domain" {
		t.Fatalf("decoded entry = (%q, %q), want (%q, %q)",
			entry.GetNodename(), entry.GetDomainname(), "test-host", "test-domain")
	}
}
