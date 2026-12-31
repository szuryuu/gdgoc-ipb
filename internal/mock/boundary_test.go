package mock

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// touchSources membaca semua .go dan go.mod. Cache `go test` hanya melacak berkas yang dibuka
// oleh proses tes sendiri, bukan oleh `go list`; tanpa ini hasil lama dipakai ulang setelah kode berubah.
func touchSources(t *testing.T) {
	t.Helper()
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "design" || d.Name() == "var" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		if strings.HasSuffix(path, ".go") || d.Name() == "go.mod" {
			_, err = os.ReadFile(path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Marketplace tiruan harus bisa dipisah dari aplikasi: tidak boleh ada jalur import ke internal/app,
// langsung maupun lewat paket lain, termasuk dari cmd/mock dan dari tes-tesnya.
func TestMockDoesNotImportApp(t *testing.T) {
	touchSources(t)
	out, err := exec.Command("go", "list", "-deps", "-test", "-f", "{{.ImportPath}}",
		"saksiretur/internal/mock/...", "saksiretur/cmd/mock").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	n := 0
	for _, pkg := range strings.Fields(string(out)) {
		n++
		if strings.HasPrefix(pkg, "saksiretur/internal/app") {
			t.Errorf("mock bergantung pada %s", pkg)
		}
	}
	if n == 0 {
		t.Fatal("go list tidak mengembalikan paket; uji ini tidak memeriksa apa pun")
	}
}
