package youtube

import (
	"testing"

	"github.com/louis49/merlinus/internal/deezer"
)

func TestNettoyerTitre(t *testing.T) {
	for entree, attendu := range map[string]string{
		"Stromae - papaoutai (Official Video)":                        "Stromae - papaoutai",
		"Queen – Bohemian Rhapsody (Official Video Remastered)":       "Queen - Bohemian Rhapsody",
		"Angèle - Balance Ton Quoi [OFFICIAL MUSIC VIDEO]":            "Angèle - Balance Ton Quoi",
		"OrelSan - La Quête [CLIP OFFICIEL]":                          "OrelSan - La Quête",
		"Orelsan - La quête (Paroles/Lyrics)":                         "Orelsan - La quête",
		"@coldplay - Yellow (Lyrics)":                                 "coldplay - Yellow",
		"Edith Piaf / La vie en rose (1946) *With lyrics*":            "Edith Piaf / La vie en rose",
		"Edith Piaf - La vie en rose (Officiel) [Live Version]":       "Edith Piaf - La vie en rose [Live Version]",
		"Queen - Bohemian Rhapsody (Live Aid 1985)":                   "Queen - Bohemian Rhapsody (Live Aid 1985)",
		"Daft Punk - Get Lucky (Official Audio) ft. Pharrell":         "Daft Punk - Get Lucky ft. Pharrell",
		"Daft Punk Get lucky Extended Version Original Video Full HD": "Daft Punk Get lucky Extended Version",
		"Dalida, Alain Delon - Paroles, paroles":                      "Dalida, Alain Delon - Paroles, paroles",
		"Dans Sa Maison Un Grand Cerf 🦌 Chanson":                      "Dans Sa Maison Un Grand Cerf Chanson",
		"Somber Sounds | Coldplay - Yellow | 2024":                    "Somber Sounds - Coldplay - Yellow",
		"(Official Video)":                                            "(Official Video)",
	} {
		if got := NettoyerTitre(entree); got != attendu {
			t.Errorf("NettoyerTitre(%q) = %q, attendu %q", entree, got, attendu)
		}
	}
}

func TestNettoyerChaine(t *testing.T) {
	for entree, attendu := range map[string]string{
		"Stromae - Topic": "Stromae", "AdeleVEVO": "Adele", "Edith Piaf Officiel": "Edith Piaf", "Coldplay": "Coldplay",
	} {
		if got := NettoyerChaine(entree); got != attendu {
			t.Errorf("NettoyerChaine(%q) = %q, attendu %q", entree, got, attendu)
		}
	}
}

func TestRequeteDeezer(t *testing.T) {
	if q := RequeteDeezer("Daft Punk - Get Lucky (Official Audio) ft. Pharrell Williams, Nile Rodgers", "Daft Punk"); q != "Daft Punk Get Lucky" {
		t.Errorf("requete : %q", q)
	}
	// Sans " - " : la chaine nettoyee complete la requete.
	if q := RequeteDeezer("La Vie En Rose", "Edith Piaf Officiel"); q != "La Vie En Rose Edith Piaf" {
		t.Errorf("requete : %q", q)
	}
}

func morceau(titre, artiste, album string, duree int) deezer.Morceau {
	return deezer.Morceau{Titre: titre, TitreCourt: titre, Artiste: artiste, Album: album, Duree: duree}
}

func TestMeilleurMorceau(t *testing.T) {
	ms := []deezer.Morceau{
		morceau("Papaoutai (Karaoke Version)", "Stromae", "Karaoke Hits", 232),
		morceau("Formidable", "Stromae", "Racine carrée", 214),
		morceau("Papaoutai", "Stromae", "NRJ Hits 2013", 232),
		morceau("Papaoutai", "Stromae", "Racine carrée", 232),
		morceau("Papaoutai", "Tribute Band", "Racine carrée", 232),
	}
	cas := []struct {
		r       Resultat
		indice  string
		attendu string // album attendu, "" si aucune correspondance
	}{
		{Resultat{Titre: "Stromae - papaoutai (Official Video)", Chaine: "Stromae", Duree: 233}, "", "Racine carrée"},
		{Resultat{Titre: "Papaoutai (Afro Soul) - Stromae", Duree: 281}, "", "Racine carrée"},              // ordre inverse
		{Resultat{Titre: "papaoutai (Lyrics)", Chaine: "7clouds", Duree: 233}, "", ""},                     // artiste inconnu...
		{Resultat{Titre: "papaoutai (Lyrics)", Chaine: "7clouds", Duree: 233}, "Stromae", "Racine carrée"}, // ...sauf s'il est saisi
		{Resultat{Titre: "Stromae - Alors on danse", Chaine: "Stromae", Duree: 200}, "Stromae", ""},
		{Resultat{Titre: "Best of Stromae | Papaoutai, Formidable...", Duree: 3600}, "", ""}, // compilation
	}
	for _, c := range cas {
		m := MeilleurMorceau(ms, c.r, c.indice)
		switch {
		case c.attendu == "" && m != nil:
			t.Errorf("%q : aucune correspondance attendue, obtenu %+v", c.r.Titre, *m)
		case c.attendu != "" && (m == nil || m.Album != c.attendu):
			t.Errorf("%q : attendu l'album %q, obtenu %+v", c.r.Titre, c.attendu, m)
		}
	}
}

func TestMeilleurMorceauVersion(t *testing.T) {
	ms := []deezer.Morceau{
		morceau("Bohemian Rhapsody", "Queen", "A Night At The Opera", 355),
		{Titre: "Bohemian Rhapsody (Live Aid)", TitreCourt: "Bohemian Rhapsody", Version: "(Live Aid)", Artiste: "Queen", Album: "Soundtrack", Duree: 360},
	}
	studio := Resultat{Titre: "Queen - Bohemian Rhapsody (Official Video)", Duree: 360}
	if m := MeilleurMorceau(ms, studio, ""); m == nil || m.Album != "A Night At The Opera" {
		t.Errorf("studio : %+v", m)
	}
	live := Resultat{Titre: "Queen - Bohemian Rhapsody (Live Aid 1985)", Duree: 165}
	m := MeilleurMorceau(ms, live, "")
	if m == nil || m.Album != "Soundtrack" {
		t.Fatalf("live : %+v", m)
	}
	if got := TitreMorceau(*m, live.Titre); got != "Queen - Bohemian Rhapsody (Live Aid)" {
		t.Errorf("titre live : %q", got)
	}
	if got := TitreMorceau(ms[1], studio.Titre); got != "Queen - Bohemian Rhapsody" {
		t.Errorf("version live ajoutee a tort : %q", got)
	}
}

func TestMorceauEponymeNeCorrespondPasALArtiste(t *testing.T) {
	ms := []deezer.Morceau{morceau("Queen", "Queen", "X", 200)}
	if m := MeilleurMorceau(ms, Resultat{Titre: "Queen - Bohemian Rhapsody"}, ""); m != nil {
		t.Errorf("le titre eponyme ne doit pas correspondre : %+v", m)
	}
}
