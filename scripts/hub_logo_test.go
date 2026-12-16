package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// fakeHub stands in for hub.docker.com: the login endpoint, the media alias
// (302 to the stored asset, 404 when there is none) and the multipart upload.
type fakeHub struct {
	mu        sync.Mutex
	logos     map[string][]byte // "ns%2Fkit" -> bytes
	uploads   []string          // repos that received a POST, in order
	rejectSVG bool              // true: the server refuses image/svg+xml, to exercise the refusal path
	// true: refuse an SVG whose root element has no width and height, as Docker Hub does.
	requireSVGSize bool
	uploadStatus   int            // non-zero: answer every upload with this status
	loginStatus    int            // non-zero: answer every login with this status
	failAssets     map[string]int // asset name -> status to answer its download with
	srv            *httptest.Server
}

func newFakeHub(t *testing.T) *fakeHub {
	t.Helper()
	h := &fakeHub{logos: map[string][]byte{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/v2/users/login/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		if h.loginStatus != 0 {
			http.Error(w, `{"detail":"Incorrect authentication credentials"}`, h.loginStatus)
			return
		}
		fmt.Fprint(w, `{"token":"test-jwt"}`)
	})
	mux.HandleFunc("/assets/", func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		name := strings.TrimPrefix(r.URL.EscapedPath(), "/assets/")
		if status, bad := h.failAssets[name]; bad {
			http.Error(w, "unavailable", status)
			return
		}
		b, ok := h.logos[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	})
	mux.HandleFunc("/api/media/repos_logo/v1/", func(w http.ResponseWriter, r *http.Request) {
		repo := strings.TrimPrefix(r.URL.EscapedPath(), "/api/media/repos_logo/v1/")
		switch r.Method {
		case http.MethodGet:
			h.mu.Lock()
			_, ok := h.logos[repo]
			h.mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			http.Redirect(w, r, "/assets/"+repo, http.StatusFound)
		case http.MethodPost:
			if r.Header.Get("Authorization") != "JWT test-jwt" {
				http.Error(w, `{"message":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			// The real endpoint takes the raw image body and judges it by Content-Type.
			ct := r.Header.Get("Content-Type")
			if ct != "image/png" && (ct != "image/svg+xml" || h.rejectSVG) {
				http.Error(w, fmt.Sprintf(`{"details":{"reason":"unsupported image type: %s"},"message":"uploaded image is invalid"}`, ct), http.StatusBadRequest)
				return
			}
			if h.uploadStatus != 0 {
				http.Error(w, `{"message":"no"}`, h.uploadStatus)
				return
			}
			b, _ := io.ReadAll(r.Body)
			if ct == "image/svg+xml" && h.requireSVGSize && !svgRootSized.Match(b) {
				http.Error(w, `{"details":{"reason":"invalid svg height"},"message":"uploaded image is invalid"}`, http.StatusBadRequest)
				return
			}
			h.mu.Lock()
			h.logos[repo] = b
			h.uploads = append(h.uploads, repo)
			h.mu.Unlock()
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{}`)
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
	})
	h.srv = httptest.NewServer(mux)
	t.Cleanup(h.srv.Close)
	return h
}

// pngOfSize is the start of a PNG: the signature and an IHDR chunk carrying the
// given dimensions. The script reads nothing past them.
func pngOfSize(width, height uint32) []byte {
	b := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	b = binary.BigEndian.AppendUint32(b, width)
	b = binary.BigEndian.AppendUint32(b, height)
	return append(b, []byte("fake-png-body")...)
}

var pngBytes = pngOfSize(400, 400)

// svgRootSized matches an SVG whose root element carries a width and a height.
var svgRootSized = regexp.MustCompile(`(?s)<svg\b[^>]*\swidth\s*=[^>]*\sheight\s*=[^>]*>`)

const svgBytes = `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"><circle r="1"/></svg>`

// repoFixture lays out a repository root with the kits a test needs. A kit's
// map holds extra files; its descriptor is written for it unless provided.
func repoFixture(t *testing.T, kits map[string]map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for kit, files := range kits {
		dir := filepath.Join(root, kit)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, ok := files[kit+".yaml"]; !ok {
			files[kit+".yaml"] = "schemaVersion: \"3\"\nkind: mixin\n"
		}
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

// withIcon returns a descriptor whose iconUrl points at an asset the fake hub serves.
func withIcon(hub *fakeHub, asset string) map[string]string {
	return map[string]string{"k.yaml": fmt.Sprintf("schemaVersion: \"3\"\nkind: mixin\niconUrl: %s/assets/%s\n", hub.srv.URL, asset)}
}

type result struct {
	outputs map[string]string
	stderr  string
	code    int
}

func runHubLogo(t *testing.T, hub *fakeHub, root, kit string, env ...string) result {
	t.Helper()
	script, err := filepath.Abs("hub-logo.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script, kit)
	cmd.Env = append(os.Environ(),
		"REPO_ROOT="+root,
		"HUB_API="+hub.srv.URL,
		"IMAGE_NAMESPACE=sbx",
		"HUB_USERNAME=bot",
		"HUB_TOKEN=secret",
		"DRY_RUN=false",
		"FORCE=false",
	)
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("run: %v\n%s", err, stderr.String())
	}
	outs := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			outs[k] = v
		}
	}
	return result{outputs: outs, stderr: stderr.String(), code: code}
}

func TestHubLogo_UploadsAndIsIdempotent(t *testing.T) {
	hub := newFakeHub(t)
	hub.logos["src-png"] = pngBytes
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-png")["k.yaml"]}})

	r := runHubLogo(t, hub, root, "vale")
	if r.code != 0 || r.outputs["action"] != "uploaded" || r.outputs["source"] != "iconUrl" {
		t.Fatalf("first run: code=%d outputs=%v stderr=%s", r.code, r.outputs, r.stderr)
	}
	if got := hub.logos["sbx%2Fvale"]; !bytes.Equal(got, pngBytes) {
		t.Fatalf("hub stored %q", got)
	}

	r = runHubLogo(t, hub, root, "vale")
	if r.code != 0 || r.outputs["action"] != "unchanged" {
		t.Fatalf("second run: code=%d outputs=%v stderr=%s", r.code, r.outputs, r.stderr)
	}
	if len(hub.uploads) != 1 {
		t.Fatalf("expected exactly one upload, got %d", len(hub.uploads))
	}

	r = runHubLogo(t, hub, root, "vale", "FORCE=true")
	if r.code != 0 || r.outputs["action"] != "uploaded" || len(hub.uploads) != 2 {
		t.Fatalf("forced run: code=%d outputs=%v uploads=%d stderr=%s", r.code, r.outputs, len(hub.uploads), r.stderr)
	}
}

func TestHubLogo_ReplacesADifferentLogo(t *testing.T) {
	hub := newFakeHub(t)
	hub.logos["sbx%2Fvale"] = []byte(svgBytes)
	hub.logos["src-png"] = pngBytes
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-png")["k.yaml"]}})
	r := runHubLogo(t, hub, root, "vale")
	if r.code != 0 || r.outputs["action"] != "uploaded" {
		t.Fatalf("code=%d outputs=%v stderr=%s", r.code, r.outputs, r.stderr)
	}
	if !bytes.Equal(hub.logos["sbx%2Fvale"], pngBytes) {
		t.Fatal("hub logo was not replaced")
	}
}

func TestHubLogo_SVGIsAccepted(t *testing.T) {
	hub := newFakeHub(t)
	hub.logos["src-svg"] = []byte(svgBytes)
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-svg")["k.yaml"]}})
	r := runHubLogo(t, hub, root, "vale")
	if r.code != 0 || r.outputs["action"] != "uploaded" {
		t.Fatalf("code=%d outputs=%v stderr=%s", r.code, r.outputs, r.stderr)
	}
}

func TestHubLogo_UploadsFromIconURL(t *testing.T) {
	hub := newFakeHub(t)
	// an external image: served by the fake hub under /assets, unrelated to the repo alias
	hub.logos["external"] = pngBytes
	desc := fmt.Sprintf("schemaVersion: \"3\"\nkind: mixin\niconUrl: %s/assets/external\n", hub.srv.URL)
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": desc}})
	r := runHubLogo(t, hub, root, "vale")
	if r.code != 0 || r.outputs["action"] != "uploaded" || r.outputs["source"] != "iconUrl" {
		t.Fatalf("code=%d outputs=%v stderr=%s", r.code, r.outputs, r.stderr)
	}
	if !bytes.Equal(hub.logos["sbx%2Fvale"], pngBytes) {
		t.Fatal("iconUrl bytes were not uploaded")
	}
}

func TestHubLogo_OwnHubAliasIsNotMirrored(t *testing.T) {
	hub := newFakeHub(t)
	desc := fmt.Sprintf("schemaVersion: \"3\"\nkind: mixin\niconUrl: %s/api/media/repos_logo/v1/sbx%%2Fvale\n", hub.srv.URL)
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": desc}})
	r := runHubLogo(t, hub, root, "vale")
	if r.code != 0 || r.outputs["action"] != "skipped" || len(hub.uploads) != 0 {
		t.Fatalf("code=%d outputs=%v uploads=%d stderr=%s", r.code, r.outputs, len(hub.uploads), r.stderr)
	}
}

func TestHubLogo_NothingToSyncIsASkip(t *testing.T) {
	hub := newFakeHub(t)
	// A logo file lying in the kit directory is NOT a source: logos are not kept in this repository.
	root := repoFixture(t, map[string]map[string]string{"vale": {"logo.png": string(pngBytes)}})
	r := runHubLogo(t, hub, root, "vale")
	if r.code != 0 || r.outputs["action"] != "skipped" || r.outputs["source"] != "none" {
		t.Fatalf("code=%d outputs=%v stderr=%s", r.code, r.outputs, r.stderr)
	}
}

// A refused logo is exit 3 by default, with the rule in the message and in the
// outputs, and nothing is uploaded. Each row is one rule.
func TestHubLogo_RefusesBadInputs(t *testing.T) {
	hub := newFakeHub(t)
	// "wide" and "unsized-no-viewbox" are the two shapes Docker Hub refused on
	// main: a 1024x1024 PNG ("maximum logo size is 1000x1000") and an SVG
	// without a size ("invalid svg height"). The nested <rect> carries a width
	// and a height on purpose: only the root element counts.
	assets := map[string][]byte{
		"junk":               []byte("this is not an image"),
		"empty":              {},
		"large":              append(append([]byte{}, pngBytes...), []byte(strings.Repeat("x", 2048))...),
		"wide":               pngOfSize(1024, 1024),
		"tall":               pngOfSize(10, 1001),
		"truncated":          pngBytes[:12],
		"unsized-no-viewbox": []byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect width="64" height="64"/></svg>`),
		"no-height":          []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="64" viewBox="0 0 64 64"><rect width="64" height="64"/></svg>`),
		"bad-viewbox":        []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64"><rect width="64" height="64"/></svg>`),
		"zero-viewbox":       []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 0 64"><rect width="64" height="64"/></svg>`),
	}
	want := map[string]string{
		"junk":               "neither PNG nor SVG",
		"empty":              "is empty",
		"large":              "over the 1024-byte cap",
		"wide":               "is a 1024x1024 PNG; Docker Hub accepts a logo of at most 1000x1000 pixels",
		"tall":               "is a 10x1001 PNG",
		"truncated":          "PNG without an IHDR header",
		"unsized-no-viewbox": "needs both a width and a height",
		"no-height":          "needs both a width and a height",
		"bad-viewbox":        "its viewBox '0 0 64' does not give a size",
		"zero-viewbox":       "its viewBox '0 0 0 64' does not give a size",
		"missing":            "could not download iconUrl",
	}
	kits := map[string]map[string]string{"missing": {"missing.yaml": withIcon(hub, "no-such-asset")["k.yaml"]}}
	for name, b := range assets {
		hub.logos[name] = b
		kits[name] = map[string]string{name + ".yaml": withIcon(hub, name)["k.yaml"]}
	}
	root := repoFixture(t, kits)
	for kit, rule := range want {
		env := []string{}
		if kit == "large" {
			env = append(env, "MAX_LOGO_BYTES=1024")
		}
		r := runHubLogo(t, hub, root, kit, env...)
		if r.code != 3 || !strings.Contains(r.stderr, rule) {
			t.Errorf("%s: code=%d stderr=%q, want exit 3 mentioning %q", kit, r.code, r.stderr, rule)
		}
		// The message names the Hub repository, so a matrix leg's log says which kit.
		if !strings.Contains(r.stderr, "error: sbx/"+kit+" logo not synced: ") {
			t.Errorf("%s: stderr=%q does not name the kit", kit, r.stderr)
		}
		if r.outputs["action"] != "refused" || !strings.Contains(r.outputs["detail"], rule) {
			t.Errorf("%s: outputs=%v, want action=refused and the rule as detail", kit, r.outputs)
		}
	}
	if len(hub.uploads) != 0 {
		t.Fatalf("nothing should have been uploaded, got %v", hub.uploads)
	}
}

// A pull request runs the script as a dry run with no credentials: the refusal
// has to happen there too, or the bad logo is merged before anything says so.
func TestHubLogo_DryRunRefusesABadLogo(t *testing.T) {
	hub := newFakeHub(t)
	hub.logos["wide"] = pngOfSize(1024, 1024)
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "wide")["k.yaml"]}})
	summary := filepath.Join(t.TempDir(), "summary.md")
	r := runHubLogo(t, hub, root, "vale", "DRY_RUN=true", "HUB_USERNAME=", "HUB_TOKEN=",
		"GITHUB_ACTIONS=true", "GITHUB_STEP_SUMMARY="+summary)
	if r.code != 3 || r.outputs["action"] != "refused" {
		t.Fatalf("code=%d outputs=%v stderr=%s", r.code, r.outputs, r.stderr)
	}
	if !strings.Contains(r.stderr, "::error title=Hub logo not synced (sbx/vale)::vale: ") ||
		!strings.Contains(r.stderr, "at most 1000x1000 pixels") {
		t.Fatalf("no error annotation naming the kit and the rule: %s", r.stderr)
	}
	if b, _ := os.ReadFile(summary); !strings.Contains(string(b), "**sbx/vale** logo not synced: ") {
		t.Fatalf("job summary = %q", b)
	}
}

// A transport failure is not a refusal: it is exit 1 under either policy, so a
// Hub or network outage is never reported as a bad logo.
func TestHubLogo_TransportErrorsAreNotRefusals(t *testing.T) {
	hub := newFakeHub(t)
	hub.failAssets = map[string]int{"flaky": http.StatusBadGateway, "limited": http.StatusTooManyRequests}
	root := repoFixture(t, map[string]map[string]string{
		"flaky":   {"flaky.yaml": withIcon(hub, "flaky")["k.yaml"]},
		"limited": {"limited.yaml": withIcon(hub, "limited")["k.yaml"]},
	})
	for kit, code := range map[string]string{"flaky": "HTTP 502", "limited": "HTTP 429"} {
		for _, policy := range []string{"fail", "warn"} {
			r := runHubLogo(t, hub, root, kit, "ON_REFUSAL="+policy)
			if r.code != 1 || !strings.Contains(r.stderr, code) || r.outputs["action"] != "" {
				t.Errorf("%s/%s: code=%d outputs=%v stderr=%q, want exit 1 mentioning %s", kit, policy, r.code, r.outputs, r.stderr, code)
			}
		}
	}
}

// ON_REFUSAL=warn is what the default branch runs: a refused logo is reported
// (output, warning annotation, job summary) and the step still succeeds.
func TestHubLogo_WarnPolicyReportsAndSucceeds(t *testing.T) {
	hub := newFakeHub(t)
	hub.logos["wide"] = pngOfSize(1024, 1024)
	root := repoFixture(t, map[string]map[string]string{
		"vale": {"vale.yaml": withIcon(hub, "wide")["k.yaml"]},
		"gone": {"gone.yaml": withIcon(hub, "no-such-asset")["k.yaml"]},
	})
	for kit, rule := range map[string]string{"vale": "is a 1024x1024 PNG", "gone": "(HTTP 404): the file is not there"} {
		summary := filepath.Join(t.TempDir(), "summary.md")
		r := runHubLogo(t, hub, root, kit, "ON_REFUSAL=warn", "GITHUB_ACTIONS=true", "GITHUB_STEP_SUMMARY="+summary)
		if r.code != 0 || r.outputs["action"] != "refused" || !strings.Contains(r.outputs["detail"], rule) {
			t.Fatalf("%s: code=%d outputs=%v stderr=%s", kit, r.code, r.outputs, r.stderr)
		}
		if !strings.Contains(r.stderr, "::warning title=Hub logo not synced (sbx/"+kit+")::"+kit+": ") || strings.Contains(r.stderr, "::error") {
			t.Fatalf("%s: want one warning annotation and no error annotation: %s", kit, r.stderr)
		}
		if b, _ := os.ReadFile(summary); !strings.Contains(string(b), "**sbx/"+kit+"** logo not synced: ") || !strings.Contains(string(b), rule) {
			t.Fatalf("%s: job summary = %q", kit, b)
		}
	}
	if len(hub.uploads) != 0 {
		t.Fatalf("nothing should have been uploaded, got %v", hub.uploads)
	}
	// Outside GitHub Actions there is no annotation to print.
	if r := runHubLogo(t, hub, root, "vale", "ON_REFUSAL=warn", "GITHUB_ACTIONS="); strings.Contains(r.stderr, "::warning") {
		t.Fatalf("annotation printed outside GitHub Actions: %s", r.stderr)
	}
	if r := runHubLogo(t, hub, root, "vale", "ON_REFUSAL=sometimes"); r.code != 2 {
		t.Fatalf("an unknown ON_REFUSAL must be a usage error, got exit %d: %s", r.code, r.stderr)
	}
}

// An SVG root with a viewBox and no size is repaired, not refused: the upload
// carries width and height taken from the viewBox and is otherwise the source.
func TestHubLogo_SVGSizeComesFromTheViewBox(t *testing.T) {
	hub := newFakeHub(t)
	hub.requireSVGSize = true
	for name, tc := range map[string]struct{ src, want string }{
		// The shape of the agentmemory icon Hub refused: a root spread over no
		// size, and a nested element that has one.
		"plain": {
			"<?xml version=\"1.0\"?>\n<!-- mark -->\n<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 64 64\" fill=\"none\">\n  <rect width=\"64\" height=\"64\"/>\n</svg>\n\n",
			"<?xml version=\"1.0\"?>\n<!-- mark -->\n<svg width=\"64\" height=\"64\" xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 64 64\" fill=\"none\">\n  <rect width=\"64\" height=\"64\"/>\n</svg>\n\n",
		},
		// Commas, a decimal, single quotes, and a root tag over several lines.
		"commas": {
			"<svg\n  viewBox='0,0, 24.5 ,12'\n  xmlns=\"http://www.w3.org/2000/svg\"><path stroke-width=\"2\" d=\"M0 0\"/></svg>",
			"<svg width=\"24.5\" height=\"12\"\n  viewBox='0,0, 24.5 ,12'\n  xmlns=\"http://www.w3.org/2000/svg\"><path stroke-width=\"2\" d=\"M0 0\"/></svg>",
		},
		// Over the cap: both sides scale together, the viewBox stays.
		"huge": {
			`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2048 1024"><circle r="1"/></svg>`,
			`<svg width="1000" height="500" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2048 1024"><circle r="1"/></svg>`,
		},
	} {
		hub.logos[name] = []byte(tc.src)
		root := repoFixture(t, map[string]map[string]string{name: {name + ".yaml": withIcon(hub, name)["k.yaml"]}})
		r := runHubLogo(t, hub, root, name)
		if r.code != 0 || r.outputs["action"] != "uploaded" {
			t.Fatalf("%s: code=%d outputs=%v stderr=%s", name, r.code, r.outputs, r.stderr)
		}
		if got := string(hub.logos["sbx%2F"+name]); got != tc.want {
			t.Fatalf("%s: hub stored\n%q\nwant\n%q", name, got, tc.want)
		}
		if !strings.Contains(r.stderr, "added from viewBox") {
			t.Fatalf("%s: the log does not say the SVG was changed: %s", name, r.stderr)
		}
		// The repaired bytes are what Hub serves now, so a second run uploads nothing.
		before := len(hub.uploads)
		if r = runHubLogo(t, hub, root, name); r.code != 0 || r.outputs["action"] != "unchanged" || len(hub.uploads) != before {
			t.Fatalf("%s: second run: code=%d outputs=%v uploads=%d", name, r.code, r.outputs, len(hub.uploads))
		}
	}
}

// An SVG that already has a size is uploaded byte for byte.
func TestHubLogo_SizedSVGIsNotRewritten(t *testing.T) {
	hub := newFakeHub(t)
	hub.requireSVGSize = true
	src := "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 512 512\" width=\"64\" height=\"64\">\n<title>x</title></svg>\n"
	hub.logos["sized"] = []byte(src)
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "sized")["k.yaml"]}})
	r := runHubLogo(t, hub, root, "vale")
	if r.code != 0 || r.outputs["action"] != "uploaded" || string(hub.logos["sbx%2Fvale"]) != src {
		t.Fatalf("code=%d outputs=%v stored=%q stderr=%s", r.code, r.outputs, hub.logos["sbx%2Fvale"], r.stderr)
	}
}

func TestHubLogo_DryRunNeverLogsInOrUploads(t *testing.T) {
	hub := newFakeHub(t)
	hub.logos["src-png"] = pngBytes
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-png")["k.yaml"]}})
	r := runHubLogo(t, hub, root, "vale", "DRY_RUN=true", "HUB_USERNAME=", "HUB_TOKEN=")
	if r.code != 0 || r.outputs["action"] != "dry-run" || len(hub.uploads) != 0 {
		t.Fatalf("code=%d outputs=%v uploads=%d stderr=%s", r.code, r.outputs, len(hub.uploads), r.stderr)
	}
}

// Hub judging the image (400 with a reason) is a refusal: exit 3 by default,
// a warning and exit 0 on the default branch. Hub's own reason is the rule.
func TestHubLogo_HubRefusalIsARefusal(t *testing.T) {
	hub := newFakeHub(t)
	hub.rejectSVG = true
	hub.logos["src-svg"] = []byte(svgBytes)
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-svg")["k.yaml"]}})
	r := runHubLogo(t, hub, root, "vale")
	if r.code != 3 || !strings.Contains(r.stderr, "HTTP 400") || !strings.Contains(r.stderr, "unsupported image type") {
		t.Fatalf("code=%d stderr=%q", r.code, r.stderr)
	}
	r = runHubLogo(t, hub, root, "vale", "ON_REFUSAL=warn")
	want := "Docker Hub refused " + hub.srv.URL + "/assets/src-svg (HTTP 400): unsupported image type: image/svg+xml"
	if r.code != 0 || r.outputs["action"] != "refused" || r.outputs["detail"] != want {
		t.Fatalf("warn: code=%d outputs=%v stderr=%q", r.code, r.outputs, r.stderr)
	}
	if len(hub.uploads) != 0 {
		t.Fatalf("a rejected upload must not be recorded, got %v", hub.uploads)
	}
}

// Anything else Hub answers at the upload is an error under either policy: a
// bad credential or an outage must fail the job, not pass as a logo warning.
func TestHubLogo_HubErrorsStillFail(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusInternalServerError} {
		hub := newFakeHub(t)
		hub.uploadStatus = status
		hub.logos["src-png"] = pngBytes
		root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-png")["k.yaml"]}})
		for _, policy := range []string{"fail", "warn"} {
			r := runHubLogo(t, hub, root, "vale", "ON_REFUSAL="+policy, "GITHUB_ACTIONS=true")
			if r.code != 1 || !strings.Contains(r.stderr, fmt.Sprintf("failed with HTTP %d", status)) {
				t.Errorf("%d/%s: code=%d stderr=%q, want exit 1", status, policy, r.code, r.stderr)
			}
			if r.outputs["action"] != "" || strings.Contains(r.stderr, "::warning") {
				t.Errorf("%d/%s: an error was reported as a refusal: outputs=%v stderr=%q", status, policy, r.outputs, r.stderr)
			}
		}
	}
}

// A login Hub refuses is an error too, under either policy.
func TestHubLogo_LoginFailureStillFails(t *testing.T) {
	hub := newFakeHub(t)
	hub.loginStatus = http.StatusUnauthorized
	hub.logos["src-png"] = pngBytes
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-png")["k.yaml"]}})
	for _, policy := range []string{"fail", "warn"} {
		if r := runHubLogo(t, hub, root, "vale", "ON_REFUSAL="+policy); r.code != 1 || r.outputs["action"] != "" || !strings.Contains(r.stderr, "error: Hub login failed") {
			t.Errorf("%s: code=%d outputs=%v stderr=%q, want exit 1", policy, r.code, r.outputs, r.stderr)
		}
	}
}
