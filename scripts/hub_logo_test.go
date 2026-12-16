package main

import (
	"bytes"
	"encoding/binary"
	"encoding/pem"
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
	"time"
)

// fakeHub stands in for hub.docker.com: the login endpoint, the media alias
// (302 to the stored asset, 404 when there is none) and the upload. It also
// serves the images an iconUrl points at, under /assets. It speaks TLS, because
// the script only downloads an https iconUrl; caFile is its certificate, which
// runHubLogo hands to curl.
type fakeHub struct {
	mu        sync.Mutex
	logos     map[string][]byte // "ns%2Fkit" -> bytes
	uploads   []string          // repos that received a POST, in order
	rejectSVG bool              // true: the server refuses image/svg+xml, to exercise the refusal path
	// true: refuse an SVG whose root element has no width and height, as Docker Hub does.
	requireSVGSize bool
	uploadStatus   int               // non-zero: answer every upload with this status
	uploadBody     string            // the body sent with uploadStatus; empty means {"message":"no"}
	dropUploads    bool              // true: close the connection on an upload, with no answer
	loginStatus    int               // non-zero: answer every login with this status
	loginBody      string            // non-empty: the body of a successful login
	failAssets     map[string]int    // asset name -> status to answer its download with
	redirects      map[string]string // asset name -> URL its download redirects to
	srv            *httptest.Server
	caFile         string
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
		if h.loginBody != "" {
			fmt.Fprint(w, h.loginBody)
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
		if to, ok := h.redirects[name]; ok {
			http.Redirect(w, r, to, http.StatusFound)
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
			if h.dropUploads {
				panic(http.ErrAbortHandler)
			}
			if h.uploadStatus != 0 {
				body := h.uploadBody
				if body == "" {
					body = `{"message":"no"}`
				}
				http.Error(w, body, h.uploadStatus)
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
	h.srv = httptest.NewTLSServer(mux)
	t.Cleanup(h.srv.Close)
	h.caFile = filepath.Join(t.TempDir(), "ca.pem")
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: h.srv.Certificate().Raw})
	if err := os.WriteFile(h.caFile, ca, 0o644); err != nil {
		t.Fatal(err)
	}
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

// runHubLogo runs the script with an environment built here, not inherited:
// under GitHub Actions the real GITHUB_ACTIONS, GITHUB_STEP_SUMMARY and
// GITHUB_OUTPUT would otherwise reach it, and every refusal test would write
// into the job summary of the run that is testing it. A test that wants one of
// them passes it in env; a later entry wins.
func runHubLogo(t *testing.T, hub *fakeHub, root, kit string, env ...string) result {
	t.Helper()
	script, err := filepath.Abs("hub-logo.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(script, kit)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + t.TempDir(),
		"TMPDIR=" + t.TempDir(),
		// curl trusts the fake hub's certificate and nothing else.
		"CURL_CA_BUNDLE=" + hub.caFile,
	}
	cmd.Env = append(cmd.Env,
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
		"wide":               "is a 1024x1024 PNG; the width and the height have to be at most 1000 (Docker Hub refuses a PNG over 1000x1000)",
		"tall":               "is a 10x1001 PNG",
		"truncated":          "PNG without an IHDR header",
		"unsized-no-viewbox": "needs both a width and a height",
		"no-height":          "has only one of width and height; it needs both a width and a height",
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
		!strings.Contains(r.stderr, "have to be at most 1000 ") {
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
		// A viewBox value wrapped over two lines, with a tab.
		"wrapped": {
			"<svg viewBox=\"0 0\r\n\t24 24\" xmlns=\"http://www.w3.org/2000/svg\"><path d=\"M0 0\"/></svg>",
			"<svg width=\"24\" height=\"24\" viewBox=\"0 0\r\n\t24 24\" xmlns=\"http://www.w3.org/2000/svg\"><path d=\"M0 0\"/></svg>",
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

// A descriptor is not trusted input: only an https iconUrl is downloaded. A
// value that starts with "-" must never reach curl as an option, and a local
// file or a plain http host is not fetched.
func TestHubLogo_OnlyHTTPSIconURLs(t *testing.T) {
	hub := newFakeHub(t)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(pngBytes) }))
	t.Cleanup(plain.Close)
	local := filepath.Join(t.TempDir(), "logo.png")
	if err := os.WriteFile(local, pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	dumped := filepath.Join(t.TempDir(), "dumped-headers")
	hub.logos["src-png"] = pngBytes
	icons := map[string]string{
		"option": "--dump-header=" + dumped + " " + hub.srv.URL + "/assets/src-png",
		"dash":   "-o" + dumped,
		"file":   "file://" + local,
		"http":   plain.URL + "/logo.png",
		"ftp":    "ftp://example.invalid/logo.png",
	}
	kits := map[string]map[string]string{}
	for kit, icon := range icons {
		kits[kit] = map[string]string{kit + ".yaml": "schemaVersion: \"3\"\nkind: mixin\niconUrl: " + icon + "\n"}
	}
	root := repoFixture(t, kits)
	for kit := range icons {
		r := runHubLogo(t, hub, root, kit)
		if r.code != 3 || r.outputs["action"] != "refused" || !strings.Contains(r.outputs["detail"], "is not an https:// URL") {
			t.Errorf("%s: code=%d outputs=%v stderr=%q, want exit 3 for a URL that is not https", kit, r.code, r.outputs, r.stderr)
		}
	}
	if _, err := os.Stat(dumped); err == nil {
		t.Errorf("curl read an iconUrl as an option and wrote %s", dumped)
	}
	if len(hub.uploads) != 0 {
		t.Fatalf("nothing should have been uploaded, got %v", hub.uploads)
	}
}

// A URL scheme is read in any case: HTTPS:// is https.
func TestHubLogo_SchemeCaseDoesNotMatter(t *testing.T) {
	hub := newFakeHub(t)
	hub.logos["external"] = pngBytes
	icon := "HTTPS://" + strings.TrimPrefix(hub.srv.URL, "https://") + "/assets/external"
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": "schemaVersion: \"3\"\nkind: mixin\niconUrl: " + icon + "\n"}})
	r := runHubLogo(t, hub, root, "vale")
	if r.code != 0 || r.outputs["action"] != "uploaded" || !bytes.Equal(hub.logos["sbx%2Fvale"], pngBytes) {
		t.Fatalf("code=%d outputs=%v stderr=%s", r.code, r.outputs, r.stderr)
	}
}

// An https iconUrl that redirects to plain http is not followed. That is a
// failed download (exit 1), not a logo.
func TestHubLogo_RedirectCannotLeaveHTTPS(t *testing.T) {
	hub := newFakeHub(t)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(pngBytes) }))
	t.Cleanup(plain.Close)
	hub.redirects = map[string]string{"hop": plain.URL + "/logo.png"}
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "hop")["k.yaml"]}})
	r := runHubLogo(t, hub, root, "vale")
	if r.code != 1 || r.outputs["action"] != "" || !strings.Contains(r.stderr, "could not download iconUrl") || len(hub.uploads) != 0 {
		t.Fatalf("code=%d outputs=%v uploads=%d stderr=%q, want exit 1 and no upload", r.code, r.outputs, len(hub.uploads), r.stderr)
	}
}

// A URL that answers 410 is gone for good, like a 404: a refusal.
func TestHubLogo_GoneIconURLIsARefusal(t *testing.T) {
	hub := newFakeHub(t)
	hub.failAssets = map[string]int{"gone": http.StatusGone}
	root := repoFixture(t, map[string]map[string]string{"gone": {"gone.yaml": withIcon(hub, "gone")["k.yaml"]}})
	r := runHubLogo(t, hub, root, "gone")
	if r.code != 3 || r.outputs["action"] != "refused" || !strings.Contains(r.outputs["detail"], "(HTTP 410): the file is not there") {
		t.Fatalf("code=%d outputs=%v stderr=%q", r.code, r.outputs, r.stderr)
	}
}

// `%` is the escape character of a workflow command, so a `%2F` in the rule is
// written `%252F` in the annotation. The output and the summary keep it as is.
func TestHubLogo_AnnotationEscapesPercent(t *testing.T) {
	hub := newFakeHub(t)
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "no%2Fsuch")["k.yaml"]}})
	summary := filepath.Join(t.TempDir(), "summary.md")
	r := runHubLogo(t, hub, root, "vale", "GITHUB_ACTIONS=true", "GITHUB_STEP_SUMMARY="+summary)
	if r.code != 3 || !strings.Contains(r.outputs["detail"], "/assets/no%2Fsuch (HTTP 404)") {
		t.Fatalf("code=%d outputs=%v stderr=%q", r.code, r.outputs, r.stderr)
	}
	annotation := ""
	for _, line := range strings.Split(r.stderr, "\n") {
		if strings.HasPrefix(line, "::error ") {
			annotation = line
		}
	}
	if !strings.Contains(annotation, "/assets/no%252Fsuch (HTTP 404)") {
		t.Fatalf("annotation = %q, want the %% escaped as %%25", annotation)
	}
	if b, _ := os.ReadFile(summary); !strings.Contains(string(b), "/assets/no%2Fsuch (HTTP 404)") {
		t.Fatalf("job summary = %q", b)
	}
}

// Nothing from the real environment reaches the script: without a test asking
// for it, a refusal prints no annotation.
func TestHubLogo_EnvironmentIsNotInherited(t *testing.T) {
	summary := filepath.Join(t.TempDir(), "summary.md")
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_STEP_SUMMARY", summary)
	hub := newFakeHub(t)
	hub.logos["junk"] = []byte("this is not an image")
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "junk")["k.yaml"]}})
	r := runHubLogo(t, hub, root, "vale")
	if r.code != 3 || strings.Contains(r.stderr, "::error") {
		t.Fatalf("code=%d stderr=%q, want a refusal with no annotation", r.code, r.stderr)
	}
	if _, err := os.Stat(summary); err == nil {
		t.Fatalf("the script wrote to the inherited GITHUB_STEP_SUMMARY")
	}
}

// MAX_LOGO_PIXELS moves the cap, for a PNG and for an SVG alike.
func TestHubLogo_PixelCapCanBeChanged(t *testing.T) {
	hub := newFakeHub(t)
	hub.logos["png"] = pngOfSize(600, 600)
	hub.logos["svg"] = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="600" height="600"/>`)
	root := repoFixture(t, map[string]map[string]string{
		"png": {"png.yaml": withIcon(hub, "png")["k.yaml"]},
		"svg": {"svg.yaml": withIcon(hub, "svg")["k.yaml"]},
	})
	for kit, rule := range map[string]string{"png": "is a 600x600 PNG; the width and the height have to be at most 512 (Docker Hub refuses a PNG over 1000x1000)", "svg": "is a 600x600 SVG"} {
		if r := runHubLogo(t, hub, root, kit, "DRY_RUN=true"); r.code != 0 || r.outputs["action"] != "dry-run" {
			t.Errorf("%s under the default cap: code=%d outputs=%v stderr=%q", kit, r.code, r.outputs, r.stderr)
		}
		if r := runHubLogo(t, hub, root, kit, "DRY_RUN=true", "MAX_LOGO_PIXELS=512"); r.code != 3 || !strings.Contains(r.outputs["detail"], rule) {
			t.Errorf("%s under MAX_LOGO_PIXELS=512: code=%d outputs=%v stderr=%q", kit, r.code, r.outputs, r.stderr)
		}
	}
}

// An SVG the script cannot read a root element from is refused under either
// policy, with a message. It used to end the script with exit 1 and no output.
func TestHubLogo_RefusesUnreadableSVG(t *testing.T) {
	hub := newFakeHub(t)
	utf16 := []byte{0xff, 0xfe}
	for _, c := range `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"/>` {
		utf16 = append(utf16, byte(c), 0)
	}
	assets := map[string][]byte{
		"uppercase":    []byte(`<SVG viewBox="0 0 10 10"></SVG>`),
		"cut-short":    []byte(`<svg viewBox="0 0 10 10"`),
		"cut-value":    []byte(`<svg viewBox="0 0 10 10`),
		"prefixed":     []byte(`<svg:svg xmlns:svg="http://www.w3.org/2000/svg" viewBox="0 0 10 10"/>`),
		"other-name":   []byte(`<svgfoo viewBox="0 0 10 10"/>`),
		"inline-html":  []byte(`<html><body><svg width="10" height="10"/></body></html>`),
		"cdata-first":  []byte(`<![CDATA[<svg width="5" height="5">]]><svg viewBox="0 0 10 10"/>`),
		"open-comment": []byte(`<!-- <svg width="5" height="5"> `),
		"utf16":        utf16,
	}
	want := map[string]string{"utf16": "is an SVG with NUL bytes"}
	kits := map[string]map[string]string{}
	for name, b := range assets {
		hub.logos[name] = b
		kits[name] = map[string]string{name + ".yaml": withIcon(hub, name)["k.yaml"]}
		if want[name] == "" {
			want[name] = "is an SVG without a readable root <svg> element"
		}
	}
	root := repoFixture(t, kits)
	for kit, rule := range want {
		if r := runHubLogo(t, hub, root, kit); r.code != 3 || r.outputs["action"] != "refused" || !strings.Contains(r.outputs["detail"], rule) {
			t.Errorf("%s: code=%d outputs=%v stderr=%q, want exit 3 mentioning %q", kit, r.code, r.outputs, r.stderr, rule)
		}
		if r := runHubLogo(t, hub, root, kit, "ON_REFUSAL=warn"); r.code != 0 || r.outputs["action"] != "refused" {
			t.Errorf("%s/warn: code=%d outputs=%v stderr=%q, want exit 0 and action=refused", kit, r.code, r.outputs, r.stderr)
		}
	}
	if len(hub.uploads) != 0 {
		t.Fatalf("nothing should have been uploaded, got %v", hub.uploads)
	}
}

// A width and a height on the root are read, not only found: each is a plain
// number of pixels, over 0 and within the cap.
func TestHubLogo_RefusesSVGSizesItCannotUse(t *testing.T) {
	hub := newFakeHub(t)
	svg := func(attrs string) []byte {
		return []byte(`<svg xmlns="http://www.w3.org/2000/svg" ` + attrs + `><rect width="1" height="1"/></svg>`)
	}
	assets := map[string][]byte{
		"over-cap":  svg(`width="5000" height="5000"`),
		"percent":   svg(`width="100%" height="100%"`),
		"words":     svg(`width="" height="abc"`),
		"unit":      svg(`width="2in" height="2in"`),
		"zero":      svg(`width="0" height="64"`),
		"tiny-view": svg(`viewBox="0 0 0.00005 0.00002"`),
		// A value is read up to 256 bytes. What is cut is never taken for a size.
		"long-view":   svg(`viewBox="0 0 10 10` + strings.Repeat(" ", 300) + `5"`),
		"long-width":  svg(`width="64` + strings.Repeat("0", 300) + `" height="64"`),
		"spaced":      svg(`width=" 64 " height="64"`),
		"lone-width":  svg(`width="64" viewBox="0 0 10 10"`),
		"long-name":   svg(`widthwidth="64" heightheight="64"`),
		"other-names": svg(`Width="64" HEIGHT="64" viewbox="0 0 10 10"`),
	}
	want := map[string]string{
		"over-cap":    "is a 5000x5000 SVG; the width and the height have to be over 0 and at most 1000",
		"percent":     "has width='100%' and height='100%'; each has to be a plain number of pixels",
		"words":       "has width='' and height='abc'",
		"unit":        "has width='2in' and height='2in'",
		"zero":        "is a 0x64 SVG",
		"tiny-view":   "its viewBox '0 0 0.00005 0.00002' does not give a size",
		"long-view":   "...' does not give a size",
		"long-width":  "0...' and height='64'; each has to be a plain number of pixels",
		"spaced":      "has width=' 64 ' and height='64'",
		"lone-width":  "has only one of width and height",
		"long-name":   "needs both a width and a height, or a viewBox to take them from",
		"other-names": "needs both a width and a height, or a viewBox to take them from",
	}
	kits := map[string]map[string]string{}
	for name, b := range assets {
		hub.logos[name] = b
		kits[name] = map[string]string{name + ".yaml": withIcon(hub, name)["k.yaml"]}
	}
	root := repoFixture(t, kits)
	for kit, rule := range want {
		if r := runHubLogo(t, hub, root, kit); r.code != 3 || r.outputs["action"] != "refused" || !strings.Contains(r.outputs["detail"], rule) {
			t.Errorf("%s: code=%d outputs=%v stderr=%q, want exit 3 mentioning %q", kit, r.code, r.outputs, r.stderr, rule)
		}
	}
	if len(hub.uploads) != 0 {
		t.Fatalf("nothing should have been uploaded, got %v", hub.uploads)
	}
}

// The root element is the one after the prolog, and its attributes are the
// ones outside quotes. An <svg> in a comment or a DOCTYPE, or the word "width"
// inside another attribute's value, does not stand for the root's size: the
// real root is the one that gets it.
func TestHubLogo_SVGRootIsTheRealRoot(t *testing.T) {
	hub := newFakeHub(t)
	hub.requireSVGSize = true
	const root10 = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect/></svg>`
	const sized10 = `<svg width="10" height="10" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect/></svg>`
	for name, tc := range map[string]struct{ src, want string }{
		"sized-comment": {
			"<?xml version=\"1.0\"?>\n<!-- old: <svg width=\"5\" height=\"5\"> -->\n" + root10,
			"<?xml version=\"1.0\"?>\n<!-- old: <svg width=\"5\" height=\"5\"> -->\n" + sized10,
		},
		"viewbox-comment": {
			"<!-- old: <svg viewBox=\"0 0 5 5\"> -->\n" + root10,
			"<!-- old: <svg viewBox=\"0 0 5 5\"> -->\n" + sized10,
		},
		"doctype-subset": {
			"<!DOCTYPE svg PUBLIC \"-//W3C//DTD SVG 1.1//EN\" \"http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd\" [\n  <!ENTITY old \"<svg width='5' height='5'>\">\n]>\n" + root10,
			"<!DOCTYPE svg PUBLIC \"-//W3C//DTD SVG 1.1//EN\" \"http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd\" [\n  <!ENTITY old \"<svg width='5' height='5'>\">\n]>\n" + sized10,
		},
		"bom-and-doctype": {
			"\xef\xbb\xbf<?xml version=\"1.0\"?>\n<!DOCTYPE svg>\n" + root10,
			"\xef\xbb\xbf<?xml version=\"1.0\"?>\n<!DOCTYPE svg>\n" + sized10,
		},
		// A `]` and a `>` inside a DOCTYPE's quoted literals end nothing, and
		// neither does a quote inside a comment of its internal subset.
		"doctype-literals": {
			"<!DOCTYPE svg SYSTEM \"a>b.dtd\" [ <!-- don't ]> --> <!ENTITY a \"x]y\"> <?pi ]> ?> ]>\n" + root10,
			"<!DOCTYPE svg SYSTEM \"a>b.dtd\" [ <!-- don't ]> --> <!ENTITY a \"x]y\"> <?pi ]> ?> ]>\n" + sized10,
		},
		// Processing instructions and comments, with a root that is not the
		// first `<svg` in the file.
		"pi-and-comments": {
			"<?xml-stylesheet href=\"<svg width='5' height='5'>\"?><!----><!-- - -- <svg width=\"5\" height=\"5\"/> -->\r\n" + root10,
			"<?xml-stylesheet href=\"<svg width='5' height='5'>\"?><!----><!-- - -- <svg width=\"5\" height=\"5\"/> -->\r\n" + sized10,
		},
		// Attributes with no space between them, a self-closing root, and a
		// size on a second, duplicate attribute that is not read.
		"tight-attributes": {
			`<svg viewBox='0 0 10 10'data-x="/>"viewBox="0 0 5 5" />`,
			`<svg width="10" height="10" viewBox='0 0 10 10'data-x="/>"viewBox="0 0 5 5" />`,
		},
		"words-in-a-value": {
			`<svg aria-label="the width = 1 height = 2 > 1" viewBox="0 0 10 10"/>`,
			`<svg width="10" height="10" aria-label="the width = 1 height = 2 > 1" viewBox="0 0 10 10"/>`,
		},
		// A size is written in plain decimals, never as 5e-05.
		"small-viewbox": {
			`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 0.0005 0.25"/>`,
			`<svg width="0.0005" height="0.25" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 0.0005 0.25"/>`,
		},
	} {
		hub.logos[name] = []byte(tc.src)
		root := repoFixture(t, map[string]map[string]string{name: {name + ".yaml": withIcon(hub, name)["k.yaml"]}})
		r := runHubLogo(t, hub, root, name)
		if r.code != 0 || r.outputs["action"] != "uploaded" {
			t.Errorf("%s: code=%d outputs=%v stderr=%s", name, r.code, r.outputs, r.stderr)
			continue
		}
		if got := string(hub.logos["sbx%2F"+name]); got != tc.want {
			t.Errorf("%s: hub stored\n%q\nwant\n%q", name, got, tc.want)
		}
	}
}

// Hub answering the upload with 413, 415 or 422 judged the image, like a 400.
// Its reason is `.details.reason`, else `.message`, else the body as sent.
func TestHubLogo_HubRefusalStatusesAndReasons(t *testing.T) {
	for _, tc := range []struct {
		status       int
		body, reason string
	}{
		{http.StatusRequestEntityTooLarge, "", "no"},
		{http.StatusUnsupportedMediaType, "", "no"},
		{http.StatusUnprocessableEntity, "", "no"},
		{http.StatusUnprocessableEntity, `{"details":{"reason":"too odd"},"message":"no"}`, "too odd"},
		{http.StatusRequestEntityTooLarge, "<html>\nRequest Entity\nToo Large", "<html> Request Entity Too Large"},
	} {
		hub := newFakeHub(t)
		hub.uploadStatus, hub.uploadBody = tc.status, tc.body
		hub.logos["src-png"] = pngBytes
		root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-png")["k.yaml"]}})
		want := fmt.Sprintf("Docker Hub refused %s/assets/src-png (HTTP %d): %s", hub.srv.URL, tc.status, tc.reason)
		r := runHubLogo(t, hub, root, "vale")
		if r.code != 3 || r.outputs["action"] != "refused" || strings.TrimSpace(r.outputs["detail"]) != want {
			t.Errorf("%d %q: code=%d outputs=%v stderr=%q, want exit 3 and detail %q", tc.status, tc.body, r.code, r.outputs, r.stderr, want)
		}
		r = runHubLogo(t, hub, root, "vale", "ON_REFUSAL=warn")
		if r.code != 0 || r.outputs["action"] != "refused" || strings.TrimSpace(r.outputs["detail"]) != want {
			t.Errorf("%d %q warn: code=%d outputs=%v stderr=%q, want exit 0 and detail %q", tc.status, tc.body, r.code, r.outputs, r.stderr, want)
		}
	}
}

// An error message is one line, whatever Hub's body holds: under GitHub Actions
// a line of it that starts with `::` would be read as a workflow command.
func TestHubLogo_ErrorBodyCannotStartAWorkflowCommand(t *testing.T) {
	hub := newFakeHub(t)
	hub.uploadStatus, hub.uploadBody = http.StatusInternalServerError, "oops\n::warning::injected-from-body"
	hub.logos["src-png"] = pngBytes
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-png")["k.yaml"]}})
	r := runHubLogo(t, hub, root, "vale", "GITHUB_ACTIONS=true")
	if r.code != 1 || !strings.Contains(r.stderr, "failed with HTTP 500: oops ::warning::injected-from-body") {
		t.Fatalf("code=%d stderr=%q", r.code, r.stderr)
	}
	for _, line := range strings.Split(r.stderr, "\n") {
		if strings.HasPrefix(line, "::") {
			t.Fatalf("Hub's body started a workflow command: %q", line)
		}
	}
}

// Neither can the logo: a line break inside the root's viewBox is a space by
// the time the value is read and logged, in a dry run and in a real one.
func TestHubLogo_LogoCannotStartAWorkflowCommand(t *testing.T) {
	hub := newFakeHub(t)
	hub.logos["cmd"] = []byte("<svg viewBox=\"0 0 10 10\n::warning title=pwn::injected-from-viewBox\"/>")
	hub.logos["cmd-cr"] = []byte("<svg width=\"10\" height=\"10\r::warning::injected-from-height\"/>")
	root := repoFixture(t, map[string]map[string]string{
		"cmd":    {"cmd.yaml": withIcon(hub, "cmd")["k.yaml"]},
		"cmd-cr": {"cmd-cr.yaml": withIcon(hub, "cmd-cr")["k.yaml"]},
	})
	for _, kit := range []string{"cmd", "cmd-cr"} {
		for _, env := range [][]string{{"DRY_RUN=true"}, {"ON_REFUSAL=warn"}, {}} {
			r := runHubLogo(t, hub, root, kit, append(env, "GITHUB_ACTIONS=true")...)
			if r.outputs["action"] != "refused" || !strings.Contains(r.stderr, "injected-from-") {
				t.Errorf("%s %v: code=%d outputs=%v stderr=%q, want a refusal that quotes the value", kit, env, r.code, r.outputs, r.stderr)
			}
			for _, line := range strings.Split(strings.ReplaceAll(r.stderr, "\r", "\n"), "\n") {
				if strings.HasPrefix(line, "::") && !strings.HasPrefix(line, "::error title=Hub logo not synced") &&
					!strings.HasPrefix(line, "::warning title=Hub logo not synced") {
					t.Errorf("%s %v: the logo started a workflow command: %q", kit, env, line)
				}
			}
		}
	}
	if len(hub.uploads) != 0 {
		t.Fatalf("nothing should have been uploaded, got %v", hub.uploads)
	}
}

// The root is found in time linear in the file's size. The logo is at a
// third-party URL: a prolog of white space, of comments, or a root tag with
// tens of thousands of attributes, each under the 1 MiB cap, used to hold the
// step for minutes, past the job's timeout.
func TestHubLogo_OddSVGsAreReadInLinearTime(t *testing.T) {
	hub := newFakeHub(t)
	const sized = `<svg width="64" height="64"/>`
	assets := map[string]string{
		"spaces-before":   "<!--<svg-->" + strings.Repeat(" ", 1000000) + sized,
		"spaces-inside":   "<svg" + strings.Repeat(" ", 1000000) + `width="64" height="64"/>`,
		"comments":        strings.Repeat("<!-- <svg -->\n", 70000) + sized,
		"attributes":      "<svg " + strings.Repeat(`data-a="b" `, 90000) + `width="64" height="64"/>`,
		"long-value":      `<svg data-a="` + strings.Repeat("a", 1000000) + `" width="64" height="64"/>`,
		"long-name":       "<svg " + strings.Repeat("a", 1000000) + `="b" width="64" height="64"/>`,
		"doctype-subset":  "<!--<svg--><!DOCTYPE svg [" + strings.Repeat("<!ENTITY a \"b\">", 60000) + "]>" + sized,
		"one-long-line":   sized[:len(sized)-2] + ">" + strings.Repeat(`<path d="M0 0"/>`, 60000) + "</svg>",
		"unclosed-prolog": "<!--<svg" + strings.Repeat(" ", 1000000),
	}
	kits := map[string]map[string]string{}
	for name, body := range assets {
		hub.logos[name] = []byte(body)
		kits[name] = map[string]string{name + ".yaml": withIcon(hub, name)["k.yaml"]}
	}
	root := repoFixture(t, kits)
	for name := range assets {
		began := time.Now()
		r := runHubLogo(t, hub, root, name, "DRY_RUN=true")
		took := time.Since(began)
		if name == "unclosed-prolog" {
			if r.code != 3 || !strings.Contains(r.outputs["detail"], "without a readable root <svg> element") {
				t.Errorf("%s: code=%d outputs=%v", name, r.code, r.outputs)
			}
		} else if r.code != 0 || r.outputs["action"] != "dry-run" || !strings.Contains(r.stderr, "width=64 height=64") {
			t.Errorf("%s: code=%d outputs=%v stderr=%q", name, r.code, r.outputs, r.stderr)
		}
		// Seconds at most on a slow runner; the quadratic scan took minutes.
		if took > 30*time.Second {
			t.Errorf("%s: took %s", name, took)
		}
		t.Logf("%s: %s", name, took.Round(time.Millisecond))
	}
}

// A Hub that cannot be reached is named as that, not as "HTTP 000000", at the
// comparison and at the upload. Both are errors, never refusals.
func TestHubLogo_UnreachableHubIsNamed(t *testing.T) {
	hub := newFakeHub(t)
	hub.logos["src-png"] = pngBytes
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-png")["k.yaml"]}})

	// The iconUrl still answers; the Hub API is a port nothing listens on.
	r := runHubLogo(t, hub, root, "vale", "DRY_RUN=true", "HUB_API=https://127.0.0.1:1")
	if r.code != 1 || r.outputs["action"] != "" || !strings.Contains(r.stderr, "error: could not reach https://127.0.0.1:1/api/media/repos_logo/v1/sbx%2Fvale") || strings.Contains(r.stderr, "000000") {
		t.Fatalf("comparison: code=%d outputs=%v stderr=%q", r.code, r.outputs, r.stderr)
	}

	hub.dropUploads = true
	r = runHubLogo(t, hub, root, "vale", "ON_REFUSAL=warn")
	if r.code != 1 || r.outputs["action"] != "" || !strings.Contains(r.stderr, "error: could not reach "+hub.srv.URL+"/api/media/repos_logo/v1/sbx%2Fvale for the upload") || strings.Contains(r.stderr, "000000") {
		t.Fatalf("upload: code=%d outputs=%v stderr=%q", r.code, r.outputs, r.stderr)
	}
}

// A login that answers 200 without a token is an error, and so is a real run
// with no credentials: exit 2, before anything is sent to Hub.
func TestHubLogo_LoginWithoutATokenAndMissingCredentials(t *testing.T) {
	hub := newFakeHub(t)
	hub.loginBody = `{}`
	hub.logos["src-png"] = pngBytes
	root := repoFixture(t, map[string]map[string]string{"vale": {"vale.yaml": withIcon(hub, "src-png")["k.yaml"]}})
	for _, policy := range []string{"fail", "warn"} {
		if r := runHubLogo(t, hub, root, "vale", "ON_REFUSAL="+policy); r.code != 1 || r.outputs["action"] != "" || !strings.Contains(r.stderr, "error: Hub login returned no token") {
			t.Errorf("%s: code=%d outputs=%v stderr=%q, want exit 1", policy, r.code, r.outputs, r.stderr)
		}
	}
	for _, env := range [][]string{{"HUB_USERNAME="}, {"HUB_TOKEN="}} {
		r := runHubLogo(t, hub, root, "vale", env...)
		if r.code != 2 || r.outputs["action"] != "" || !strings.Contains(r.stderr, "error: HUB_USERNAME and HUB_TOKEN are required to upload (set DRY_RUN=true to only check)\n") {
			t.Errorf("%v: code=%d outputs=%v stderr=%q, want exit 2", env, r.code, r.outputs, r.stderr)
		}
	}
	if len(hub.uploads) != 0 {
		t.Fatalf("nothing should have been uploaded, got %v", hub.uploads)
	}
}
