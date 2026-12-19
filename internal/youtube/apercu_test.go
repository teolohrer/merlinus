package youtube

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/louis49/merlinus/internal/deezer"
)

func jpegTest(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCarreCentre(t *testing.T) {
	jpg, err := carreCentre(jpegTest(t, 320, 180))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(jpg))
	if err != nil || cfg.Width != 128 || cfg.Height != 128 {
		t.Fatalf("attendu 128x128 : %+v %v", cfg, err)
	}
}

func TestRequetesDeezer(t *testing.T) {
	r := Resultat{Titre: "Stromae - Formidable", Chaine: "Stromae"}
	qs := requetesDeezer(r, `Stro"mae`, "Papaoutai")
	attendu := []string{`artist:"Stro mae" track:"Papaoutai"`, "Stro mae Papaoutai", "Stro mae Stromae Formidable"}
	if strings.Join(qs, "|") != strings.Join(attendu, "|") {
		t.Errorf("requetes : %q", qs)
	}
	if qs := requetesDeezer(r, "", ""); len(qs) != 1 || qs[0] != "Stromae Formidable" {
		t.Errorf("sans saisie : %q", qs)
	}
}

// TestApercevoir : Deezer et les vignettes YouTube simules par un serveur local.
func TestApercevoir(t *testing.T) {
	carre, large := jpegTest(t, 500, 500), jpegTest(t, 1280, 720)
	var requetes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/search":
			requetes = append(requetes, r.URL.Query().Get("q"))
			json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{
				"id": 1, "title": "Papaoutai", "title_short": "Papaoutai", "duration": 232,
				"artist": map[string]any{"name": "Stromae"},
				"album":  map[string]any{"title": "Racine carrée", "cover_big": "http://" + r.Host + "/cover.jpg"},
			}}})
		case r.URL.Path == "/cover.jpg":
			w.Write(carre)
		case strings.HasSuffix(r.URL.Path, "/maxresdefault.jpg"):
			http.NotFound(w, r) // repli sur hq720
		case strings.HasSuffix(r.URL.Path, "/hq720.jpg"):
			w.Write(large)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	sauveDz, sauveVi := deezer.BaseURL, baseVignettes
	deezer.BaseURL, baseVignettes = srv.URL, srv.URL+"/vi/"
	defer func() { deezer.BaseURL, baseVignettes = sauveDz, sauveVi }()

	ap := Apercevoir(Resultat{ID: "dQw4w9WgXcQ", Titre: "papaoutai (Lyrics) 🎵", Chaine: "7clouds", Duree: 233}, "Stromae", "Papaoutai")
	if ap.Deezer == nil {
		t.Fatalf("variante Deezer attendue (requetes %q)", requetes)
	}
	if ap.Deezer.Titre != "Stromae - Papaoutai" || ap.Deezer.Detail != "Racine carrée" || len(ap.Deezer.JPEG()) == 0 {
		t.Errorf("variante Deezer : %+v", *ap.Deezer)
	}
	if !strings.HasPrefix(ap.Deezer.Image, "data:image/jpeg;base64,") {
		t.Errorf("image Deezer : %.40s", ap.Deezer.Image)
	}
	if ap.YouTube.Titre != "papaoutai" || ap.YouTube.TitreBoite != "papaoutai" || len(ap.YouTube.JPEG()) == 0 {
		t.Errorf("variante YouTube : %+v", ap.YouTube)
	}
	if len(requetes) != 1 || requetes[0] != `artist:"Stromae" track:"Papaoutai"` {
		t.Errorf("requetes Deezer : %q", requetes)
	}
}
