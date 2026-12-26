package notices

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// phoneLists writes a folder like client/apps/mobile/licences.
func phoneLists(t *testing.T, android, native string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{
		"android.txt": android, "native.json": native, "texts/Apache-2.0.txt": "Apache text", "texts/fmt.txt": "fmt text",
	} {
		file := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(body), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const (
	knownNative = `{
		"licences": {"The Apache Software License, Version 2.0": "Apache-2.0", "MIT License": "MIT"},
		"android": {"com.fmt": {"licence": "MIT", "texts": ["fmt"], "source": "https://example.org/fmt"}},
		"inside": [{"name": "fmt", "catalog": "fmt", "licence": "MIT", "texts": ["fmt"], "source": "https://example.org/fmt"}],
		"pods": {"Images": {"licence": "MIT", "texts": ["fmt"], "source": "https://example.org/images"}},
		"notInApp": {"sqlite3": "only when asked for", "flags": "not built"}
	}`
	reactNativeCatalog = "[versions]\nokhttp = \"4\"\n# Native Dependencies\nfmt=\"12.1.0\"\nflags=\"2\"\n\n[libraries]\nx = \"1\"\n"
)

func TestThePhoneListNamesNativeLibrariesWithTheirLicences(t *testing.T) {
	dir := phoneLists(t, "androidx.core:core@1.2.3\tThe Apache Software License, Version 2.0\ncom.fmt:fmt@1.0\tThe MIT\n", knownNative)
	parts, err := Native(dir, []string{"Images", "sqlite3"}, reactNativeCatalog)
	if err != nil {
		t.Fatal(err)
	}
	got, err := RenderPhone(parts)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\nandroid androidx.core:core@1.2.3\n    Apache-2.0, https://mvnrepository.com/artifact/androidx.core/core/1.2.3\n",
		"\nandroid com.fmt:fmt@1.0\n    MIT, https://example.org/fmt\n",
		"\nnative fmt@12.1.0\n    MIT, https://example.org/fmt\n",
		"\nios Images\n    MIT, https://example.org/images\n",
		"\nandroid androidx.core:core@1.2.3 (Apache-2.0)\n\nApache text\n",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

func TestANativeLibraryWithoutALicenceFailsByName(t *testing.T) {
	apache := "\tThe Apache Software License, Version 2.0\n"
	for _, c := range []struct{ name, android, native, catalog, pod, want string }{
		{"a licence nobody looked at", "org.new:lib@1.0\tGPL\n", knownNative, reactNativeCatalog, "Images", `org.new:lib@1.0 has a licence native.json does not know: "GPL"`},
		{"no licence at all", "org.new:lib@1.0\t\n", knownNative, reactNativeCatalog, "Images", "org.new:lib@1.0 has a licence"},
		{"MIT without its author's text", "org.new:lib@1.0\tMIT License\n", knownNative, reactNativeCatalog, "Images", "org.new:lib needs a licence, a source and a text"},
		{"a text that isn't there", "org.new:lib@1.0" + apache, strings.Replace(knownNative, `["fmt"]`, `["gone"]`, 2), reactNativeCatalog, "Images", "texts/gone.txt"},
		{"a new pod", "", knownNative, reactNativeCatalog, "Brand-New", "the pod Brand-New"},
		{"a new library in React Native", "", knownNative, strings.Replace(reactNativeCatalog, "\n\n", "\nsimd=\"3\"\n\n", 1), "Images", "built with simd"},
	} {
		if _, err := Native(phoneLists(t, c.android, c.native), []string{c.pod}, c.catalog); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

func TestAllTextsFindsTheLicencesOfCodeAPackageCarries(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"LICENSE", "vendor/zip/LICENSE", "node_modules/other/LICENSE"} {
		file := filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(name), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	texts, err := AllTexts(root)
	if err != nil || len(texts) != 2 || texts[0].File != "LICENSE" || texts[1].File != "vendor/zip/LICENSE" {
		t.Errorf("%v %v", texts, err)
	}
}
