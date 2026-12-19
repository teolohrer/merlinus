package youtube

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/draw"
	"image/jpeg"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/louis49/merlinus/internal/deezer"
	"github.com/louis49/merlinus/internal/httpx"
	"github.com/louis49/merlinus/internal/library"
	"github.com/louis49/merlinus/internal/playlist"
)

// Variante : titre et illustration proposes pour l'histoire importee, tels
// qu'ils seront enregistres puis envoyes a la boite.
type Variante struct {
	Titre      string `json:"titre"`      // titre enregistre (complet)
	TitreBoite string `json:"titreBoite"` // titre ecrit sur la boite (nettoye, 63 octets)
	Detail     string `json:"detail"`     // album (Deezer) ou chaine (YouTube)
	Image      string `json:"image"`      // data URL du JPEG 128x128 de la boite, "" si aucune
	jpg        []byte
}

// JPEG : l'illustration 128x128 a enregistrer (nil si aucune).
func (v Variante) JPEG() []byte { return v.jpg }

// Apercu : ce que donnerait l'import d'une video.
type Apercu struct {
	ID      string    `json:"id"`
	Deezer  *Variante `json:"deezer,omitempty"` // nil sans correspondance sure
	YouTube Variante  `json:"youtube"`          // titre nettoye, vignette recadree
}

func nouvelleVariante(titre, detail string, jpg []byte) Variante {
	v := Variante{Titre: titre, TitreBoite: playlist.TitreBoite(titre), Detail: detail, jpg: jpg}
	if len(jpg) > 0 {
		v.Image = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpg)
	}
	return v
}

// Apercevoir prepare les deux variantes d'une video. artiste et morceau sont
// ceux saisis par l'utilisateur (l'un ou l'autre peut etre vide).
func Apercevoir(r Resultat, artiste, morceau string) Apercu {
	var (
		wg    sync.WaitGroup
		jpgYT []byte
		m     *deezer.Morceau
	)
	wg.Add(2)
	go func() { defer wg.Done(); jpgYT = VignetteCarree(r.ID) }()
	go func() { defer wg.Done(); m = TrouverMorceau(r, artiste, morceau) }()
	wg.Wait()

	ap := Apercu{ID: r.ID, YouTube: nouvelleVariante(NettoyerTitre(r.Titre), r.Chaine, jpgYT)}
	if m != nil {
		jpg, err := library.ImageJPEG128(m.Pochette)
		if err != nil {
			jpg = jpgYT
		}
		v := nouvelleVariante(TitreMorceau(*m, r.Titre), m.Album, jpg)
		ap.Deezer = &v
	}
	return ap
}

// TitreMorceau : "Artiste - Titre", avec la version Deezer ("(Live)",
// "(Remix)"...) seulement si la video est elle aussi de cette version.
func TitreMorceau(m deezer.Morceau, titreVideo string) string {
	t := m.TitreCourt
	if m.Version != "" {
		version, yt := normaliser(m.Version), normaliser(titreVideo)
		for _, mot := range motsVersion {
			if !strings.HasPrefix(mot, "remaster") && contient(version, mot) && contient(yt, mot) {
				t += " " + m.Version
				break
			}
		}
	}
	return espaces(m.Artiste + " - " + t)
}

// Recherches Deezer mises en cache : une recherche "artiste + morceau" sert a
// tous les apercus d'une meme liste de resultats.
var cacheDeezer = struct {
	sync.Mutex
	m map[string][]deezer.Morceau
}{m: map[string][]deezer.Morceau{}}

func chercherDeezer(q string) []deezer.Morceau {
	cacheDeezer.Lock()
	ms, ok := cacheDeezer.m[q]
	cacheDeezer.Unlock()
	if ok {
		return ms
	}
	ms, err := deezer.Chercher(q, 15)
	if err != nil {
		return nil // erreur reseau : non mise en cache, on reessaiera
	}
	cacheDeezer.Lock()
	if len(cacheDeezer.m) > 500 {
		cacheDeezer.m = map[string][]deezer.Morceau{}
	}
	cacheDeezer.m[q] = ms
	cacheDeezer.Unlock()
	return ms
}

// requetesDeezer : recherches a essayer dans l'ordre. Avec artiste ET morceau
// saisis : recherche ciblee, puis texte libre ; en dernier recours (video
// d'un autre morceau dans les resultats), une recherche tiree de la video.
func requetesDeezer(r Resultat, artiste, morceau string) []string {
	sansGuillemets := func(s string) string { return espaces(strings.ReplaceAll(s, `"`, " ")) }
	artiste, morceau = sansGuillemets(artiste), sansGuillemets(morceau)
	var qs []string
	if artiste != "" && morceau != "" {
		qs = append(qs, `artist:"`+artiste+`" track:"`+morceau+`"`, artiste+" "+morceau)
	}
	q := RequeteDeezer(r.Titre, r.Chaine)
	if artiste != "" && !contient(normaliser(q), normaliser(artiste)) {
		q = artiste + " " + q
	}
	return append(qs, q)
}

// TrouverMorceau cherche sur Deezer le morceau d'une video ; nil si aucun ne
// correspond surement.
func TrouverMorceau(r Resultat, artiste, morceau string) *deezer.Morceau {
	for _, q := range requetesDeezer(r, artiste, morceau) {
		if m := MeilleurMorceau(chercherDeezer(q), r, artiste); m != nil {
			return m
		}
	}
	return nil
}

var clientImages = &http.Client{Timeout: 20 * time.Second}

// VignetteCarree : la vignette HD de la video, recadree au centre en carre
// puis rendue en JPEG 128x128 (plutot qu'une image 16:9 reduite sur fond
// flou). Repli sur des vignettes plus petites ; nil si aucune.
func VignetteCarree(id string) []byte {
	for _, nom := range []string{"maxresdefault.jpg", "hq720.jpg", "mqdefault.jpg"} {
		data, statut, err := httpx.Get(clientImages, baseVignettes+id+"/"+nom, httpx.Options{UA: "Merlinus", Plafond: 8 << 20})
		if err != nil || statut != http.StatusOK || len(data) < 2048 {
			continue
		}
		if jpg, err := carreCentre(data); err == nil {
			return jpg
		}
	}
	return nil
}

// carreCentre recadre une image au carre (centre) et la rend en 128x128.
func carreCentre(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	c := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-c)/2, b.Min.Y+(b.Dy()-c)/2
	carre := image.NewRGBA(image.Rect(0, 0, c, c))
	draw.Draw(carre, carre.Bounds(), img, image.Pt(x0, y0), draw.Src)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, carre, &jpeg.Options{Quality: 95}); err != nil {
		return nil, err
	}
	return library.JPEG128FromBytes(buf.Bytes())
}
