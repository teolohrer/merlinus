// Package deezer : recherche de morceaux dans l'API publique de Deezer (sans
// cle), pour retrouver titre, artiste et pochette d'une musique importee.
package deezer

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/louis49/merlinus/internal/httpx"
)

// BaseURL : racine de l'API (remplacee dans les tests).
var BaseURL = "https://api.deezer.com"

// Morceau : un resultat de recherche.
type Morceau struct {
	ID         int64
	Titre      string // titre complet, version incluse ("... (Remastered 2011)")
	TitreCourt string // titre sans la version
	Version    string // ex. "(Live)", "(Remastered 2011)"
	Duree      int    // secondes
	Rang       int    // popularite
	Artiste    string
	Album      string
	Pochette   string // URL de la pochette 500x500
}

var client = &http.Client{Timeout: 15 * time.Second}

// Debit : l'API limite a 50 requetes / 5 s par IP. On espace les appels
// (une vingtaine d'apercus partent en meme temps apres une recherche).
var (
	muDebit      sync.Mutex
	dernierAppel time.Time
	Espacement   = 120 * time.Millisecond
)

func attendreTour() {
	muDebit.Lock()
	defer muDebit.Unlock()
	if d := Espacement - time.Since(dernierAppel); d > 0 {
		time.Sleep(d)
	}
	dernierAppel = time.Now()
}

type reponse struct {
	Data []struct {
		ID           int64  `json:"id"`
		Title        string `json:"title"`
		TitleShort   string `json:"title_short"`
		TitleVersion string `json:"title_version"`
		Duration     int    `json:"duration"`
		Rank         int    `json:"rank"`
		Artist       struct {
			Name string `json:"name"`
		} `json:"artist"`
		Album struct {
			Title       string `json:"title"`
			CoverBig    string `json:"cover_big"`
			CoverMedium string `json:"cover_medium"`
		} `json:"album"`
	} `json:"data"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Chercher renvoie au plus n morceaux pour la requete (texte libre).
func Chercher(requete string, n int) ([]Morceau, error) {
	u := BaseURL + "/search?limit=" + strconv.Itoa(n) + "&q=" + url.QueryEscape(requete)
	for essai := 0; ; essai++ {
		attendreTour()
		corps, statut, err := httpx.Get(client, u, httpx.Options{UA: "Merlinus", Plafond: 4 << 20,
			Delais: []time.Duration{500 * time.Millisecond}})
		if err != nil {
			return nil, err
		}
		if statut != http.StatusOK {
			return nil, fmt.Errorf("deezer : HTTP %d", statut)
		}
		var r reponse
		if err := json.Unmarshal(corps, &r); err != nil {
			return nil, fmt.Errorf("deezer : reponse illisible : %w", err)
		}
		if r.Error != nil {
			// Code 4 : quota depasse, renvoye avec un statut 200.
			if r.Error.Code == 4 && essai == 0 {
				time.Sleep(1500 * time.Millisecond)
				continue
			}
			return nil, fmt.Errorf("deezer : %s", r.Error.Message)
		}
		out := make([]Morceau, 0, len(r.Data))
		for _, d := range r.Data {
			poch := d.Album.CoverBig
			if poch == "" {
				poch = d.Album.CoverMedium
			}
			court := d.TitleShort
			if court == "" {
				court = d.Title
			}
			out = append(out, Morceau{ID: d.ID, Titre: d.Title, TitreCourt: court, Version: d.TitleVersion,
				Duree: d.Duration, Rang: d.Rank, Artiste: d.Artist.Name, Album: d.Album.Title, Pochette: poch})
		}
		return out, nil
	}
}
